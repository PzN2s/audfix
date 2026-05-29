package healer

import (
	"github.com/reham/audfix/internal/audio"
)

// FixFunc takes the Healer and the full diagnostic Status,
// and returns zero or more healing actions for a specific issue.
type FixFunc func(*Healer, *audio.Status) []ActionResult

// Rule links an IssueType to its fix function.
// Priority determines execution order (lower = first).
type Rule struct {
	IssueType audio.IssueType
	Priority  int
	Fix       FixFunc
}

// Rules is the ordered rule set. Each issue maps to exactly one resolver.
// Override this slice to extend or replace the built-in behaviour.
var Rules = []Rule{
	{IssueType: audio.IssueAlsaMuted, Priority: 10, Fix: fixMutedChannels},
	{IssueType: audio.IssueModuleMissing, Priority: 20, Fix: fixMissingModules},
	{IssueType: audio.IssueAlsaNoCard, Priority: 30, Fix: fixNoAlsaCard},
	{IssueType: audio.IssueServerDead, Priority: 40, Fix: fixDeadServer},
	{IssueType: audio.IssueNoSink, Priority: 50, Fix: fixNoSink},
	{IssueType: audio.IssueStaleConfig, Priority: 60, Fix: fixStaleConfig},
	{IssueType: audio.IssueUserNotInGroup, Priority: 70, Fix: fixUserGroup},
	{IssueType: audio.IssueModuleBlacklisted, Priority: 80, Fix: fixBlacklist},
	{IssueType: audio.IssueServerConflict, Priority: 90, Fix: fixServerConflict},
	{IssueType: audio.IssueFirmwareMissing, Priority: 100, Fix: fixFirmwareMissing},
	{IssueType: audio.IssueFirmwareError, Priority: 110, Fix: fixFirmwareError},
	{IssueType: audio.IssueMissingPackages, Priority: 120, Fix: fixMissingPackages},
}

// ── Fix implementations ─────────────────────────────────

func fixMutedChannels(h *Healer, s *audio.Status) []ActionResult {
	var r []ActionResult
	mixers := h.det.CheckALSAMixers()
	handled := map[string]bool{}
	for _, m := range mixers {
		if handled[m.Name] {
			continue
		}
		handled[m.Name] = true
		if m.Muted {
			r = append(r, h.UnmuteAlsa(m.Name))
		}
		if m.VolumePct < 50 {
			r = append(r, h.SetAlsaVolume(m.Name, 75))
		}
	}
	if len(mixers) == 0 {
		for _, name := range []string{"Master", "PCM", "Front", "Speaker"} {
			result := h.UnmuteAlsa(name)
			if result.Success {
				r = append(r, result)
				h.SetAlsaVolume(name, 75)
				break
			}
		}
	}
	return r
}

func fixMissingModules(h *Healer, _ *audio.Status) []ActionResult {
	var r []ActionResult
	for _, mod := range audio.RequiredModules {
		r = append(r, h.ReloadModule(string(mod)))
	}
	return r
}

func fixNoAlsaCard(h *Healer, _ *audio.Status) []ActionResult {
	var r []ActionResult
	r = append(r, h.ReprobeAlsa())
	r = append(r, h.ResetAlsaState())
	return r
}

func fixDeadServer(h *Healer, _ *audio.Status) []ActionResult {
	var r []ActionResult
	srv := h.det.DetectServer()
	switch srv {
	case audio.PipeWire:
		r = append(r, h.RestartAudioStack()...)
		r = append(r, h.EnableService("wireplumber"))
	case audio.PulseAudio:
		r = append(r, h.RestartService("pulseaudio"))
		r = append(r, h.EnableService("pulseaudio"))
	}
	return r
}

func fixNoSink(h *Healer, _ *audio.Status) []ActionResult {
	var r []ActionResult
	srv := h.det.DetectServer()
	switch srv {
	case audio.PipeWire:
		r = append(r, h.RestartAudioStack()...)
	case audio.PulseAudio:
		r = append(r, h.RestartService("pulseaudio"))
	}
	return r
}

func fixStaleConfig(h *Healer, _ *audio.Status) []ActionResult {
	return []ActionResult{h.RemoveStaleConfig()}
}

func fixUserGroup(h *Healer, _ *audio.Status) []ActionResult {
	return []ActionResult{h.AddUserToAudioGroup()}
}

func fixBlacklist(h *Healer, s *audio.Status) []ActionResult {
	if len(s.BlacklistedModules) > 0 {
		return []ActionResult{h.FixModuleBlacklist(s.BlacklistedModules)}
	}
	return nil
}

func fixServerConflict(h *Healer, s *audio.Status) []ActionResult {
	if s.ServerConflict != "" {
		return []ActionResult{h.StopConflictingServer(s)}
	}
	return nil
}

func fixFirmwareMissing(h *Healer, _ *audio.Status) []ActionResult {
	if !h.det.CheckFirmware() {
		r := []ActionResult{h.InstallFirmware()}
		r = append(r, h.ReprobeAlsa())
		r = append(r, h.ResetAlsaState())
		return r
	}
	return nil
}

func fixFirmwareError(h *Healer, _ *audio.Status) []ActionResult {
	r := []ActionResult{h.InstallFirmware()}
	r = append(r, h.ReprobeAlsa())
	r = append(r, h.ResetAlsaState())
	return r
}

func fixMissingPackages(h *Healer, s *audio.Status) []ActionResult {
	if len(s.MissingPackages) > 0 {
		return []ActionResult{h.InstallPackages(s.MissingPackages)}
	}
	return nil
}
