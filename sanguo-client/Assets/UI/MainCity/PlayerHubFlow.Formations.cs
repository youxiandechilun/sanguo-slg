using System;
using System.Collections.Generic;
using System.Threading;
using System.Threading.Tasks;
using Sanguo.Domains.Formation;
using Sanguo.Network;
using Sanguo.UI.PlayerHub.Formation;

namespace Sanguo.UI
{
    internal sealed partial class PlayerHubFlow
    {
        private sealed class EditableFormation
        {
            public FormationPreset Preset;
            public readonly List<FormationSlot>[] Squads;
            public int SelectedSquad;
            public bool IsDirty;

            public EditableFormation(FormationMode mode, FormationPreset preset)
            {
                Preset = preset;
                Squads = new List<FormationSlot>[mode == FormationMode.Sandtable ? 3 : 1];
                for (int i = 0; i < Squads.Length; i++)
                    Squads[i] = i < preset.Draft.Squads.Count ? new List<FormationSlot>(preset.Draft.Squads[i].Slots) : new List<FormationSlot>(6);
            }

            public bool IsOnAnotherSquad(long generalId)
            {
                for (int index = 0; index < Squads.Length; index++)
                    if (index != SelectedSquad && Squads[index].Exists(slot => slot.GeneralInstanceId == generalId)) return true;
                return false;
            }

            public FormationDraft BuildDraft()
            {
                int count = Squads.Length;
                while (count > 0 && Squads[count - 1].Count == 0) count--;
                var squads = new FormationSquad[count];
                for (int index = 0; index < count; index++)
                {
                    var slots = Squads[index];
                    if (slots.Count == 0) return null;
                    var before = index < Preset.Draft.Squads.Count ? Preset.Draft.Squads[index] : null;
                    long commander = before?.CommanderInstanceId ?? 0;
                    long vanguard = before?.VanguardInstanceId ?? 0;
                    if (!slots.Exists(slot => slot.GeneralInstanceId == commander)) commander = slots[0].GeneralInstanceId;
                    if (!slots.Exists(slot => slot.GeneralInstanceId == vanguard)) vanguard = 0;
                    squads[index] = new FormationSquad(slots, before?.FormationId ?? 0, commander, vanguard,
                        before?.TreasureId, before?.MountTrait ?? 0);
                }
                return new FormationDraft(squads);
            }
        }

        public void OpenFormations(FormationMode initialMode, Func<CancellationToken, Task> onSaved)
        {
            var panel = FormationRosterPanel.TryMount(_host);
            if (panel == null) { _feedback("布阵页面资源尚未就绪。"); return; }
            Attach(panel, panel.ShowError, panel.SetPending);
            var modes = new Dictionary<FormationMode, EditableFormation>();
            var mode = initialMode;
            IReadOnlyList<OwnedGeneral> owned = Array.Empty<OwnedGeneral>();
            string feedback = null;

            void Render()
            {
                if (!modes.TryGetValue(mode, out var current)) return;
                var displayed = current.Squads[current.SelectedSquad];
                var heroes = new FormationRosterHero[owned.Count];
                for (int i = 0; i < heroes.Length; i++)
                {
                    var hero = owned[i];
                    bool hasConfig = _app.Config.Generals.TryGetValue(hero.GeneralId, out var config);
                    bool anotherSquad = current.IsOnAnotherSquad(hero.GeneralInstanceId);
                    heroes[i] = new FormationRosterHero
                    {
                        InstanceId = hero.GeneralInstanceId,
                        GeneralId = hero.GeneralId,
                        Troop = hasConfig ? config.Troop : null,
                        Stars = hero.Stars,
                        Name = hasConfig ? config.Name.Replace('·', '-') : $"武将 {hero.GeneralId}",
                        Detail = hasConfig ? $"{config.QualityLabel}  {hero.Stars}星" : $"{hero.Stars}星",
                        CanPlace = !anotherSquad, UnavailableReason = anotherSquad ? "已上阵同玩法的其他队伍" : null
                    };
                }
                var draft = current.BuildDraft();
                bool valid = draft != null && _app.Formation.Validate(mode, draft) == FormationValidation.Valid;
                panel.Show(new FormationRosterViewState
                {
                    Mode = mode, SelectedSquad = current.SelectedSquad, SquadCount = current.Squads.Length, Slots = displayed,
                    Heroes = heroes, Summary = $"已上阵 {displayed.Count}/6  已保存版本 {current.Preset.Version}",
                    CanEdit = true, CanSave = current.IsDirty && valid,
                    CanPublish = !current.IsDirty && mode == FormationMode.Arena && displayed.Count == 6 && current.Preset.Version > 0,
                    SaveUnavailableReason = valid ? null : draft == null ? "请先补齐前一队" : "请检查武将与实物锦囊是否重复",
                    SaveStatus = feedback
                });
            }

            async Task Load(CancellationToken token)
            {
                var snapshot = await _app.Formation.RefreshAsync(token);
                owned = await _app.Formation.RefreshOwnedAsync(token);
                for (int i = (int)FormationMode.Pve; i <= (int)FormationMode.Imperial; i++)
                {
                    var key = (FormationMode)i;
                    modes[key] = new EditableFormation(key, snapshot.PresetFor(key));
                }
                Render();
            }

            panel.CloseRequested += Close;
            panel.RetryRequested += Retry;
            panel.ModeSelected += select => { if (modes.ContainsKey(select)) { mode = select; feedback = null; Render(); } };
            panel.SquadSelected += squad =>
            {
                var current = modes[mode];
                if ((uint)squad >= current.Squads.Length) return;
                current.SelectedSquad = squad;
                feedback = null;
                Render();
            };
            panel.PlaceRequested += (row, col, id) =>
            {
                var current = modes[mode];
                if ((uint)row >= 3 || (uint)col >= 4 || current.IsOnAnotherSquad(id)) return;
                bool known = false;
                foreach (var hero in owned)
                    if (hero.GeneralInstanceId == id) { known = true; break; }
                if (!known) return;
                var slots = current.Squads[current.SelectedSquad];
                int origin = slots.FindIndex(slot => slot.GeneralInstanceId == id);
                int target = slots.FindIndex(slot => slot.Row == row && slot.Col == col);
                if (target >= 0 && origin == target || origin < 0 && target < 0 && slots.Count >= 6) return;
                long stratagem = origin >= 0 ? slots[origin].StratagemInstanceId : 0;
                if (origin >= 0) slots.RemoveAt(origin);
                if (target >= 0) slots.RemoveAt(origin >= 0 && origin < target ? target - 1 : target);
                slots.Add(new FormationSlot(row, col, id, stratagem));
                current.IsDirty = true;
                feedback = null;
                Render();
            };
            panel.RemoveRequested += (row, col) =>
            {
                var current = modes[mode];
                if (current.Squads[current.SelectedSquad].RemoveAll(slot => slot.Row == row && slot.Col == col) == 0) return;
                current.IsDirty = true;
                feedback = null;
                Render();
            };
            panel.SaveRequested += () =>
            {
                var writingMode = mode;
                var current = modes[writingMode];
                var draft = current.BuildDraft();
                if (!current.IsDirty || draft == null || _app.Formation.Validate(writingMode, draft) != FormationValidation.Valid) return;
                long version = current.Preset.Version;
                string id = _app.NewRequestId();
                Run(async token =>
                {
                    try { await _app.Formation.SaveAsync(writingMode, version, draft, id, token); }
                    catch (GameApiException error) when (error.HttpStatus == 409)
                    {
                        var latest = (await _app.Formation.RefreshAsync(token)).PresetFor(writingMode);
                        modes[writingMode] = new EditableFormation(writingMode, latest) { SelectedSquad = current.SelectedSquad };
                        feedback = $"服务器编队已更新至版本 {latest.Version}，请核对当前编队后再操作。";
                        Render();
                        return;
                    }
                    current.Preset = _app.Formation.Store.Snapshot.PresetFor(writingMode);
                    current.IsDirty = false;
                    feedback = $"已保存版本 {current.Preset.Version}";
                    Render();
                    if (onSaved != null) await onSaved(token);
                });
            };
            panel.PublishRequested += () =>
            {
                var current = modes[mode];
                if (mode != FormationMode.Arena || current.IsDirty || current.Squads[0].Count != 6 || current.Preset.Version <= 0) return;
                string id = _app.NewRequestId();
                Run(async token =>
                {
                    await _app.Formation.PublishDefenseAsync(current.Preset.Version, id, token);
                    feedback = "正式校场防守镜像已发布";
                    Render();
                });
            };
            panel.ShowLoading("正在读取五套出战编队…");
            Run(Load);
        }
    }
}
