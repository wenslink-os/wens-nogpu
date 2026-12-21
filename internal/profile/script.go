package profile

// collectorScript is a read-only inventory: it queries CIM/WMI, the display
// adapter class registry key and storage cmdlets, and prints one JSON object.
const collectorScript = `
$ErrorActionPreference = 'SilentlyContinue'
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$r = [ordered]@{}
$r.cpu = @(Get-CimInstance Win32_Processor | Select-Object Name, NumberOfCores, NumberOfLogicalProcessors, MaxClockSpeed)
$r.gpu = @(Get-CimInstance Win32_VideoController | Select-Object Name, AdapterRAM, DriverVersion, PNPDeviceID, Status)
$r.gpumem = @(Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}\0*' | Select-Object DriverDesc, @{n='QwMemorySize';e={$v = $_.'HardwareInformation.qwMemorySize'; if ($null -ne $v) { [int64]$v }}}, @{n='MemorySize';e={$v = $_.'HardwareInformation.MemorySize'; if ($v -is [byte[]]) { if ($v.Length -ge 8) { [BitConverter]::ToInt64($v, 0) } elseif ($v.Length -ge 4) { [int64][BitConverter]::ToUInt32($v, 0) } } elseif ($null -ne $v) { [int64]$v }}})
$r.cs = Get-CimInstance Win32_ComputerSystem | Select-Object TotalPhysicalMemory, Manufacturer, Model
$r.os = Get-CimInstance Win32_OperatingSystem | Select-Object Caption, Version, BuildNumber, FreePhysicalMemory
$r.pdisk = @(Get-PhysicalDisk | Select-Object @{n='DeviceId';e={[string]$_.DeviceId}}, FriendlyName, @{n='MediaType';e={[string]$_.MediaType}}, @{n='BusType';e={[string]$_.BusType}}, Size)
$r.part = @(Get-Partition | Where-Object { $_.DriveLetter } | Select-Object @{n='DriveLetter';e={[string]$_.DriveLetter}}, DiskNumber)
$r.net = @(Get-NetAdapter -Physical | Where-Object { $_.Status -eq 'Up' } | Select-Object Name, InterfaceDescription, LinkSpeed, @{n='LinkBps';e={[uint64]$_.ReceiveLinkSpeed}})
$r.battery = @(Get-CimInstance Win32_Battery).Count
$r.sysdrive = [string]$env:SystemDrive
[pscustomobject]$r | ConvertTo-Json -Depth 4 -Compress
`
