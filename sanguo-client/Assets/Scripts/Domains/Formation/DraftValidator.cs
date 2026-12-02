using System;
using System.Collections.Generic;

namespace Sanguo.Domains.Formation
{
    public enum FormationValidation
    {
        Valid, MissingDraft, UnknownMode, TooManySquads, InvalidSquad, TooManySlots,
        InvalidCell, DuplicateCell, InvalidGeneral, DuplicateGeneral, InvalidStratagem,
        DuplicateStratagem, CommanderNotDeployed, VanguardNotDeployed
    }

    internal sealed class DraftValidator
    {
        private readonly HashSet<int> _formationIds;

        public DraftValidator(IEnumerable<int> formationIds)
        {
            if (formationIds != null) _formationIds = new HashSet<int>(formationIds);
        }

        public FormationValidation Validate(FormationMode mode, FormationDraft draft)
        {
            if (draft == null) return FormationValidation.MissingDraft;
            if ((uint)mode > (uint)FormationMode.Imperial) return FormationValidation.UnknownMode;
            if (draft.Squads.Count > (mode == FormationMode.Sandtable ? 3 : 1))
                return FormationValidation.TooManySquads;

            Span<long> heroes = stackalloc long[18];
            Span<long> stratagems = stackalloc long[18];
            var heroCount = 0;
            var stratagemCount = 0;

            foreach (var squad in draft.Squads)
            {
                if (squad == null || squad.FormationId < 0 || squad.MountTrait < 0 ||
                    (squad.FormationId != 0 && _formationIds != null && !_formationIds.Contains(squad.FormationId)))
                    return FormationValidation.InvalidSquad;
                if (squad.Slots.Count > 6) return FormationValidation.TooManySlots;
                var usedCells = 0;
                var teamStart = heroCount;

                foreach (var slot in squad.Slots)
                {
                    if ((uint)slot.Row >= 3 || (uint)slot.Col >= 4) return FormationValidation.InvalidCell;
                    var cell = 1 << (slot.Row * 4 + slot.Col);
                    if ((usedCells & cell) != 0) return FormationValidation.DuplicateCell;
                    usedCells |= cell;

                    if (slot.GeneralInstanceId <= 0) return FormationValidation.InvalidGeneral;
                    if (Contains(heroes.Slice(0, heroCount), slot.GeneralInstanceId)) return FormationValidation.DuplicateGeneral;
                    heroes[heroCount++] = slot.GeneralInstanceId;

                    if (slot.StratagemInstanceId < 0) return FormationValidation.InvalidStratagem;
                    if (slot.StratagemInstanceId == 0) continue;
                    if (Contains(stratagems.Slice(0, stratagemCount), slot.StratagemInstanceId))
                        return FormationValidation.DuplicateStratagem;
                    stratagems[stratagemCount++] = slot.StratagemInstanceId;
                }

                var team = heroes.Slice(teamStart, heroCount - teamStart);
                if (squad.CommanderInstanceId != 0 && !Contains(team, squad.CommanderInstanceId))
                    return FormationValidation.CommanderNotDeployed;
                if (squad.VanguardInstanceId != 0 && !Contains(team, squad.VanguardInstanceId))
                    return FormationValidation.VanguardNotDeployed;
            }

            return FormationValidation.Valid;
        }

        private static bool Contains(ReadOnlySpan<long> list, long value)
        {
            for (var i = 0; i < list.Length; i++)
                if (list[i] == value) return true;
            return false;
        }
    }
}
