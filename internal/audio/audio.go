package audio

type ServerType int

const (
	PipeWire ServerType = iota
	PulseAudio
	ALSAOnly
	None
)

func (s ServerType) String() string {
	switch s {
	case PipeWire:
		return "PipeWire"
	case PulseAudio:
		return "PulseAudio"
	case ALSAOnly:
		return "ALSA (no server)"
	default:
		return "None"
	}
}

type ModuleInfo struct {
	Name   string
	Loaded bool
}

type ServiceInfo struct {
	Name   string
	Active bool
	Status string
}

type AlsaMixer struct {
	Name      string
	Muted     bool
	HasVolume bool
	VolumePct int
}

type SoundCard struct {
	ID     int
	Name   string
	Driver string
	Chip   string
}

type IssueType int

const (
	IssueServerDead IssueType = iota
	IssueModuleMissing
	IssueAlsaMuted
	IssueAlsaNoCard
	IssueUserNotInGroup
	IssueStaleConfig
	IssueNoSink
	IssueFirmwareMissing
	IssueModuleBlacklisted
	IssueServerConflict
	IssueFirmwareError
	IssueMissingPackages
)

func (i IssueType) String() string {
	switch i {
	case IssueServerDead:
		return "audio server is not running"
	case IssueModuleMissing:
		return "required kernel module not loaded"
	case IssueAlsaMuted:
		return "ALSA mixer channel is muted"
	case IssueAlsaNoCard:
		return "no ALSA sound card detected"
	case IssueUserNotInGroup:
		return "user not in the 'audio' group"
	case IssueStaleConfig:
		return "stale PulseAudio/PipeWire config files"
	case IssueNoSink:
		return "no active audio output device"
	case IssueFirmwareMissing:
		return "missing audio firmware"
	case IssueModuleBlacklisted:
		return "audio kernel module blacklisted"
	case IssueServerConflict:
		return "multiple audio servers running"
	case IssueFirmwareError:
		return "firmware load error detected"
	case IssueMissingPackages:
		return "missing audio packages"
	default:
		return "unknown issue"
	}
}

type Issue struct {
	Type     IssueType
	Desc     string
	Severity int // 0=info, 1=warning, 2=critical
}

type Status struct {
	Server             ServerType
	Distro             string
	ServerOk           bool
	KernelOk           bool
	UserOk             bool
	ConfigOk           bool
	AlsaOk             bool
	HasSink            bool
	FirmwareOk         bool
	Modules            []ModuleInfo
	Services           []ServiceInfo
	Mixers             []AlsaMixer
	Issues             []Issue
	Logs               []string
	SoundCards         []SoundCard
	MissingPackages    []string
	BlacklistedModules []string
	FirmwareErrors     []string
	ServerConflict     string
}

type KernelModule string

const (
	ModSndHdaIntel     KernelModule = "snd_hda_intel"
	ModSndUsbAudio     KernelModule = "snd_usb_audio"
	ModSndSocSkl       KernelModule = "snd_soc_skl"
	ModSndSocSstAtom   KernelModule = "snd_soc_sst_atom"
	ModSnd             KernelModule = "snd"
	ModSndPcm          KernelModule = "snd_pcm"
	ModSndPcmDmaengine KernelModule = "snd_pcm_dmaengine"
	ModSndTimer        KernelModule = "snd_timer"
	ModSndHdaCore      KernelModule = "snd_hda_core"
	ModSndHdaCodec     KernelModule = "snd_hda_codec"
	ModSndHdaGeneric   KernelModule = "snd_hda_codec_generic"
	ModSndHdaRealtek   KernelModule = "snd_hda_codec_realtek"
	ModSndSocAcp       KernelModule = "snd_soc_acp"
	ModSndSocDummy     KernelModule = "snd_soc_dummy"
)

var RequiredModules = []KernelModule{
	ModSnd,
	ModSndPcm,
	ModSndTimer,
	ModSndHdaCore,
	ModSndHdaCodec,
}
