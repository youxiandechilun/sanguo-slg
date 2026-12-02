package battle

import "slices"

func (e *effectRuntime) put(u *runtimeUnit, inst *effectInstance) {
	if u == nil {
		return
	}
	s := e.state(u)
	for i, old := range s.active {
		if old.key == inst.key && old.source == inst.source && old.statusID == inst.statusID && old.origin == inst.origin {
			if inst.shield > 0 {
				inst.shield = max(inst.shield, old.shield)
			}
			s.active[i] = e.allocateEffect(*inst)
			e.retireEffect(old)
			return
		}
	}
	s.active = append(s.active, e.allocateEffect(*inst))
}

func (e *effectRuntime) allocateEffect(value effectInstance) *effectInstance {
	if e.freeEffect == nil {
		// Fixed-size blocks keep addresses stable as the battle's peak use grows.
		block := new([8]effectInstance)
		for i := range len(block) - 1 {
			block[i].freeNext = &block[i+1]
		}
		e.freeEffect = &block[0]
	}
	inst := e.freeEffect
	e.freeEffect = inst.freeNext
	*inst = value
	return inst
}

func (e *effectRuntime) retireEffect(inst *effectInstance) {
	// In-flight DOT, shield and chain snapshots can still read this slot.
	inst.freeNext = e.retired
	e.retired = inst
}

func (e *effectRuntime) recycleEffects() {
	// No active effect snapshot survives the start of the next frame.
	for e.retired != nil {
		inst := e.retired
		e.retired = inst.freeNext
		*inst = effectInstance{freeNext: e.freeEffect}
		e.freeEffect = inst
	}
}

func (e *effectRuntime) removeEffectAt(state *unitEffects, i int) {
	e.retireEffect(state.active[i])
	state.active = slices.Delete(state.active, i, i+1)
}

func (e *effectRuntime) removeEffects(state *unitEffects, match func(*effectInstance) bool) {
	state.active = slices.DeleteFunc(state.active, func(inst *effectInstance) bool {
		if !match(inst) {
			return false
		}
		e.retireEffect(inst)
		return true
	})
}
