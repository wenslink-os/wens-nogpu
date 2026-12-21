package profile

// SchemaVersion is incremented on any breaking change to Profile.
const SchemaVersion = 1

// Machine classes defined in Master Plan v3.0, section 2.
const (
	ClassT1 = "T1" // no discrete GPU, working integrated GPU
	ClassT2 = "T2" // no usable GPU or driver
	ClassT3 = "T3" // system drive on HDD
	ClassT4 = "T4" // low RAM (8 GB or less)
)

type Profile struct {
	SchemaVersion    int          `json:"schema_version"`
	Tool             string       `json:"tool"`
	CollectedAt      string       `json:"collected_at"`
	System           System       `json:"system"`
	CPU              CPU          `json:"cpu"`
	GPUs             []GPU        `json:"gpus"`
	Memory           Memory       `json:"memory"`
	Disks            []Disk       `json:"disks"`
	SystemDrive      string       `json:"system_drive"`
	SystemDriveMedia string       `json:"system_drive_media"`
	Network          []NetAdapter `json:"network"`
	Summary          Summary      `json:"summary"`
	Classes          []string     `json:"classes"`
	Warnings         []string     `json:"warnings"`
}

type System struct {
	Manufacturer string `json:"manufacturer"`
	Model        string `json:"model"`
	OS           string `json:"os"`
	OSVersion    string `json:"os_version"`
	OSBuild      string `json:"os_build"`
	HasBattery   bool   `json:"has_battery"`
}

type CPU struct {
	Model         string   `json:"model"`
	Vendor        string   `json:"vendor"`
	CoresPhysical int      `json:"cores_physical"`
	Threads       int      `json:"threads"`
	MaxClockMHz   int      `json:"max_clock_mhz"`
	Hybrid        bool     `json:"hybrid"`
	ISA           []string `json:"isa"`
	Source        string   `json:"source"`
}

type GPU struct {
	Name              string `json:"name"`
	Vendor            string `json:"vendor"`
	Type              string `json:"type"` // integrated|discrete|software|no_driver|virtual|unknown
	TypeConfidence    string `json:"type_confidence"`
	Driver            string `json:"driver_version"`
	Status            string `json:"status"`
	DedicatedMB       int64  `json:"dedicated_mb"`
	DedicatedMBSource string `json:"dedicated_mb_source"`
	PNPDeviceID       string `json:"pnp_device_id"`
}

type Memory struct {
	TotalMB     int64 `json:"total_mb"`
	AvailableMB int64 `json:"available_mb"`
}

type Disk struct {
	Number       string   `json:"number"`
	Model        string   `json:"model"`
	Media        string   `json:"media"`
	MediaSource  string   `json:"media_source"`
	Bus          string   `json:"bus"`
	SizeGB       float64  `json:"size_gb"`
	DriveLetters []string `json:"drive_letters"`
}

type NetAdapter struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	LinkSpeed   string `json:"link_speed"`
	RxLinkMbps  int64  `json:"rx_link_mbps"`
}

type Summary struct {
	HasDiscreteGPU   bool `json:"has_discrete_gpu"`
	HasIntegratedGPU bool `json:"has_integrated_gpu"`
	HasUsableGPU     bool `json:"has_usable_gpu"`
	HDDPresent       bool `json:"hdd_present"`
}
