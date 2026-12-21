package profile

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/wenslink-os/wens-nogpu/internal/cpuinfo"
)

type rawRoot struct {
	CPU      json.RawMessage `json:"cpu"`
	GPU      json.RawMessage `json:"gpu"`
	GPUMem   json.RawMessage `json:"gpumem"`
	CS       json.RawMessage `json:"cs"`
	OS       json.RawMessage `json:"os"`
	PDisk    json.RawMessage `json:"pdisk"`
	Part     json.RawMessage `json:"part"`
	Net      json.RawMessage `json:"net"`
	Battery  flexInt         `json:"battery"`
	SysDrive flexString      `json:"sysdrive"`
}

type rawCPU struct {
	Name                      flexString `json:"Name"`
	NumberOfCores             flexInt    `json:"NumberOfCores"`
	NumberOfLogicalProcessors flexInt    `json:"NumberOfLogicalProcessors"`
	MaxClockSpeed             flexInt    `json:"MaxClockSpeed"`
}

type rawGPU struct {
	Name          flexString `json:"Name"`
	AdapterRAM    flexInt    `json:"AdapterRAM"`
	DriverVersion flexString `json:"DriverVersion"`
	PNPDeviceID   flexString `json:"PNPDeviceID"`
	Status        flexString `json:"Status"`
}

type rawGPUMem struct {
	DriverDesc   flexString `json:"DriverDesc"`
	QwMemorySize flexInt    `json:"QwMemorySize"`
	MemorySize   flexInt    `json:"MemorySize"`
}

type rawCS struct {
	TotalPhysicalMemory flexInt    `json:"TotalPhysicalMemory"`
	Manufacturer        flexString `json:"Manufacturer"`
	Model               flexString `json:"Model"`
}

type rawOS struct {
	Caption            flexString `json:"Caption"`
	Version            flexString `json:"Version"`
	BuildNumber        flexString `json:"BuildNumber"`
	FreePhysicalMemory flexInt    `json:"FreePhysicalMemory"`
}

type rawPDisk struct {
	DeviceID     flexString `json:"DeviceId"`
	FriendlyName flexString `json:"FriendlyName"`
	MediaType    flexString `json:"MediaType"`
	BusType      flexString `json:"BusType"`
	Size         flexInt    `json:"Size"`
}

type rawPart struct {
	DriveLetter flexString `json:"DriveLetter"`
	DiskNumber  flexInt    `json:"DiskNumber"`
}

type rawNet struct {
	Name                 flexString `json:"Name"`
	InterfaceDescription flexString `json:"InterfaceDescription"`
	LinkSpeed            flexString `json:"LinkSpeed"`
	LinkBps              flexInt    `json:"LinkBps"`
}

var letterRe = regexp.MustCompile(`^[A-Za-z]`)

// Build converts the collector's raw JSON into a Profile. It never invents
// values: anything missing is left zero/empty and reported in Warnings.
func Build(raw []byte, cpu cpuinfo.Info, now time.Time, tool string) (*Profile, error) {
	var root rawRoot
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("parse collector output: %w", err)
	}
	p := &Profile{
		SchemaVersion: SchemaVersion,
		Tool:          tool,
		CollectedAt:   now.UTC().Format(time.RFC3339),
		GPUs:          []GPU{},
		Disks:         []Disk{},
		Network:       []NetAdapter{},
		Warnings:      []string{},
	}
	warn := func(format string, a ...any) { p.Warnings = append(p.Warnings, fmt.Sprintf(format, a...)) }

	// CPU
	cpus, err := decodeList[rawCPU](root.CPU)
	if err != nil {
		return nil, fmt.Errorf("cpu: %w", err)
	}
	p.CPU = CPU{Vendor: cpu.Vendor, Hybrid: cpu.Hybrid, ISA: cpu.ISA, Source: "wmi+cpuid"}
	if p.CPU.ISA == nil {
		p.CPU.ISA = []string{}
	}
	if !cpu.Supported {
		p.CPU.Source = "wmi"
		warn("CPUID not available on this architecture; ISA and hybrid flags unknown")
	}
	if len(cpus) == 0 {
		warn("Win32_Processor returned no data")
		p.CPU.Model = cpu.Brand
	} else {
		for _, c := range cpus { // multi-socket: sum cores/threads
			p.CPU.CoresPhysical += int(c.NumberOfCores.Value)
			p.CPU.Threads += int(c.NumberOfLogicalProcessors.Value)
			if int(c.MaxClockSpeed.Value) > p.CPU.MaxClockMHz {
				p.CPU.MaxClockMHz = int(c.MaxClockSpeed.Value)
			}
		}
		p.CPU.Model = string(cpus[0].Name)
		if p.CPU.Model == "" {
			p.CPU.Model = cpu.Brand
		}
	}

	// GPU
	gpus, err := decodeList[rawGPU](root.GPU)
	if err != nil {
		return nil, fmt.Errorf("gpu: %w", err)
	}
	mems, err := decodeList[rawGPUMem](root.GPUMem)
	if err != nil {
		warn("GPU registry memory data unreadable: %v", err)
		mems = nil
	}
	if len(gpus) == 0 {
		warn("Win32_VideoController returned no adapters")
	}
	for _, g := range gpus {
		out := GPU{
			Name:        string(g.Name),
			Driver:      string(g.DriverVersion),
			Status:      string(g.Status),
			PNPDeviceID: string(g.PNPDeviceID),
		}
		var bytesVal int64
		for _, m := range mems {
			if !strings.EqualFold(string(m.DriverDesc), out.Name) {
				continue
			}
			if m.QwMemorySize.Valid && m.QwMemorySize.Value > 0 {
				bytesVal, out.DedicatedMBSource = m.QwMemorySize.Value, "registry_qwMemorySize"
			} else if m.MemorySize.Valid && m.MemorySize.Value > 0 {
				bytesVal, out.DedicatedMBSource = m.MemorySize.Value, "registry_MemorySize"
			}
			if bytesVal > 0 {
				break
			}
		}
		if bytesVal == 0 && g.AdapterRAM.Valid && g.AdapterRAM.Value > 0 {
			bytesVal, out.DedicatedMBSource = g.AdapterRAM.Value, "wmi_AdapterRAM_capped_4GB"
		}
		if bytesVal == 0 {
			out.DedicatedMBSource = "unavailable"
		}
		out.DedicatedMB = bytesVal >> 20
		out.Vendor, out.Type, out.TypeConfidence = classifyGPU(out.Name, out.PNPDeviceID, bytesVal)
		if out.Status != "" && !strings.EqualFold(out.Status, "OK") {
			warn("GPU %q reports status %q", out.Name, out.Status)
		}
		if out.Type == "no_driver" {
			warn("GPU %q has no vendor driver installed (Microsoft Basic Display Adapter)", out.Name)
		}
		switch out.Type {
		case "discrete":
			p.Summary.HasDiscreteGPU = true
		case "integrated":
			p.Summary.HasIntegratedGPU = true
		}
		p.GPUs = append(p.GPUs, out)
	}
	p.Summary.HasUsableGPU = p.Summary.HasDiscreteGPU || p.Summary.HasIntegratedGPU

	// System + memory
	if css, err := decodeList[rawCS](root.CS); err == nil && len(css) > 0 {
		p.System.Manufacturer = string(css[0].Manufacturer)
		p.System.Model = string(css[0].Model)
		p.Memory.TotalMB = css[0].TotalPhysicalMemory.Value >> 20
	} else {
		warn("Win32_ComputerSystem returned no data")
	}
	if oss, err := decodeList[rawOS](root.OS); err == nil && len(oss) > 0 {
		p.System.OS = string(oss[0].Caption)
		p.System.OSVersion = string(oss[0].Version)
		p.System.OSBuild = string(oss[0].BuildNumber)
		p.Memory.AvailableMB = oss[0].FreePhysicalMemory.Value / 1024
	} else {
		warn("Win32_OperatingSystem returned no data")
	}
	p.System.HasBattery = root.Battery.Value > 0

	// Disks
	pdisks, err := decodeList[rawPDisk](root.PDisk)
	if err != nil {
		return nil, fmt.Errorf("pdisk: %w", err)
	}
	parts, err := decodeList[rawPart](root.Part)
	if err != nil {
		return nil, fmt.Errorf("partition: %w", err)
	}
	letters := map[string][]string{}
	for _, pt := range parts {
		l := strings.ToUpper(strings.TrimSpace(string(pt.DriveLetter)))
		if !letterRe.MatchString(l) || !pt.DiskNumber.Valid {
			continue
		}
		key := fmt.Sprint(pt.DiskNumber.Value)
		letters[key] = append(letters[key], l[:1]+":")
	}
	if len(pdisks) == 0 {
		warn("Get-PhysicalDisk returned no data")
	}
	p.SystemDrive = strings.ToUpper(strings.TrimSpace(string(root.SysDrive)))
	p.SystemDriveMedia = "Unknown"
	for _, d := range pdisks {
		bus := normalizeBus(string(d.BusType))
		media, src := normalizeMedia(string(d.MediaType), bus)
		dl := letters[string(d.DeviceID)]
		sort.Strings(dl)
		if dl == nil {
			dl = []string{}
		}
		disk := Disk{
			Number:       string(d.DeviceID),
			Model:        string(d.FriendlyName),
			Media:        media,
			MediaSource:  src,
			Bus:          bus,
			SizeGB:       math.Round(float64(d.Size.Value)/1e9*10) / 10,
			DriveLetters: dl,
		}
		if media == "HDD" {
			p.Summary.HDDPresent = true
		}
		for _, l := range dl {
			if l == p.SystemDrive {
				p.SystemDriveMedia = media
			}
		}
		p.Disks = append(p.Disks, disk)
	}
	if p.SystemDriveMedia == "Unknown" && len(pdisks) > 0 {
		warn("could not determine media type of system drive %s", p.SystemDrive)
	}

	// Network
	nets, err := decodeList[rawNet](root.Net)
	if err != nil {
		warn("network adapter data unreadable: %v", err)
	}
	for _, n := range nets {
		p.Network = append(p.Network, NetAdapter{
			Name:        string(n.Name),
			Description: string(n.InterfaceDescription),
			LinkSpeed:   string(n.LinkSpeed),
			RxLinkMbps:  n.LinkBps.Value / 1_000_000,
		})
	}

	p.Classes = classes(p)
	return p, nil
}
