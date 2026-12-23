package main

import (
	"context"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// toolsAPI serves Settings > Machines, Skills and the logs card for the current
// target. Every change holds the target in the operation gate (askWait
// while a dialog waits on the user) and asks in a native dialog the page
// cannot answer.
func (d *desktop) toolsAPI() *core.ToolsAPI {
	return &core.ToolsAPI{
		Machines: func(ctx context.Context) (core.MachineList, error) {
			return withTarget(d, func(t core.Target) (core.MachineList, error) { return d.machines.List(ctx, t) })
		},
		ScanMachine: func(ctx context.Context, alias string) (core.MachineCheck, error) {
			return held(d, core.OpMachines, func(t core.Target, h *core.OpHold) (core.MachineCheck, error) {
				return d.machines.Scan(ctx, t, alias, d.confirmer(ctx, h))
			})
		},
		CheckMachine: func(ctx context.Context, cancel bool) (core.MachineCheck, error) {
			return held(d, core.OpMachines, func(t core.Target, _ *core.OpHold) (core.MachineCheck, error) {
				if cancel {
					d.machines.Forget(t)
					return core.MachineCheck{}, nil
				}
				return d.machines.Check(ctx, t)
			})
		},
		AddMachine: func(ctx context.Context, label string) (core.MachineAdded, error) {
			return held(d, core.OpMachines, func(t core.Target, h *core.OpHold) (core.MachineAdded, error) {
				return d.machines.Add(ctx, t, label, d.confirmer(ctx, h))
			})
		},
		RemoveMachine: func(ctx context.Context, id string) (core.MachineRemoved, error) {
			return held(d, core.OpMachines, func(t core.Target, h *core.OpHold) (core.MachineRemoved, error) {
				return d.machines.Remove(ctx, t, id, func(c core.MachineRemoveChoice) int {
					n := d.askChoice(ctx, c.Title, c.Message, c.Choices)
					if n >= 0 {
						h.Keep()
					}
					return n
				})
			})
		},
		EnableMachine: func(ctx context.Context, id string, on bool) (core.MachineEnabled, error) {
			return held(d, core.OpMachines, func(t core.Target, _ *core.OpHold) (core.MachineEnabled, error) {
				return d.machines.SetEnabled(ctx, t, id, on)
			})
		},
		UserKey: func(ctx context.Context, create bool) (core.UserKey, error) {
			return withTarget(d, func(t core.Target) (core.UserKey, error) {
				return d.machines.UserKey(ctx, t, create, d.confirmer(ctx, nil))
			})
		},
		MachineHosts: func(ctx context.Context) (core.MachineHosts, error) {
			return withTarget(d, func(t core.Target) (core.MachineHosts, error) { return d.machines.Hosts(ctx, t) })
		},
		Logs: func(ctx context.Context, which string, lines int) (core.LogsAnswer, error) {
			return withTarget(d, func(t core.Target) (core.LogsAnswer, error) { return d.logs.Read(ctx, t, which, lines) })
		},
		CleanLogs: func(ctx context.Context) (core.LogsCleaned, error) {
			return held(d, core.OpLogs, func(t core.Target, h *core.OpHold) (core.LogsCleaned, error) {
				return d.logs.Clean(ctx, t, d.confirmer(ctx, h))
			})
		},
		Skills: func(ctx context.Context) (core.SkillsStatus, error) {
			return withTarget(d, func(t core.Target) (core.SkillsStatus, error) { return d.skills.Status(ctx, t) })
		},
		ChangeSkill: func(ctx context.Context, r core.SkillsRequest) (core.SkillsStatus, error) {
			return held(d, core.OpSkills, func(t core.Target, _ *core.OpHold) (core.SkillsStatus, error) {
				return d.skills.Change(ctx, t, r)
			})
		},
	}
}

// withTarget runs f on the current target.
func withTarget[T any](d *desktop, f func(core.Target) (T, error)) (T, error) {
	var zero T
	b := d.current()
	if b == nil {
		return zero, errNoTarget
	}
	return f(b.Target)
}

// held runs f on the current target while op holds it in the gate: askWait
// until a dialog said yes (the confirmer keeps it then), and released when
// f returns.
func held[T any](d *desktop, op string, f func(core.Target, *core.OpHold) (T, error)) (T, error) {
	return withTarget(d, func(t core.Target) (T, error) {
		var zero T
		hold, err := d.gate.Hold(t.ID, op, askWait)
		if err != nil {
			return zero, err
		}
		defer hold.Release()
		return f(t, hold)
	})
}

// confirmer asks a native dialog's question; a yes keeps h (nil: none)
// until the change ends. Cancel is the default button of a risky one.
func (d *desktop) confirmer(ctx context.Context, h *core.OpHold) func(core.MachineConfirm) bool {
	return func(c core.MachineConfirm) bool {
		if !d.askDefault(ctx, c.Title, c.Message, c.Yes, !c.Risky) {
			return false
		}
		h.Keep()
		return true
	}
}

// askChoice asks message in a native dialog with a button per choice and
// Cancel (the default): the index of the choice, -1 after Cancel, after
// askWait without an answer, or when ctx ends first.
func (d *desktop) askChoice(ctx context.Context, title, message string, choices []string) int {
	answer := make(chan int, 1)
	dlg := d.app.Dialog.Question().SetTitle(title).SetMessage(message)
	for i, c := range choices {
		dlg.AddButton(c).OnClick(func() { answer <- i })
	}
	no := dlg.AddButton(d.tr("cancel"))
	dlg.SetCancelButton(no)
	dlg.SetDefaultButton(no)
	no.OnClick(func() { answer <- -1 })
	dlg.Show()
	timer := time.NewTimer(askWait)
	defer timer.Stop()
	select {
	case n := <-answer:
		return n
	case <-timer.C:
	case <-ctx.Done():
	}
	return -1
}
