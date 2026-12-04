using System;
using System.Collections.Generic;
using System.Globalization;
using System.Threading;
using Sanguo.App;
using Sanguo.Domains.Growth;
using Sanguo.Network;
using Sanguo.UI.Growth.Hero;
using Sanguo.UI.PlayerHub;
using UnityEngine.UIElements;

namespace Sanguo.UI
{
    public sealed partial class GeneralsPanelController
    {
        private static readonly string[] FormalEquipmentSlots = { "weapon", "helm", "armor", "boots" };
        private GameApp _formalGrowthApp;
        private CancellationToken _formalGrowthLifetime;
        private VisualElement _formalGrowthHost;
        private HeroGrowthDetailView _formalGrowthView;
        private GeneralBondView _formalBondView;
        private GeneralTalentView _formalTalentView;
        private RebirthPreview _formalRebirth;
        private bool _formalGrowthPending;
        private int _formalJadeSlot = 1;
        private GrowthStatus _renderedFormalGrowth;
        private GeneralDetailTab _renderedFormalTab;
        private int _renderedFormalSlot;
        private RebirthPreview _renderedFormalRebirth;
        private string _renderedFormalSelection;
        private IReadOnlyList<GrowthItem> _renderedFormalItems;
        private string _formalTalentBranch = "pojun";
        private int _formalTalentNode = 1;
        private string _formalStratagemKey;
        private bool _formalInheritanceOpen;
        private int _formalInheritanceTarget;
        private InheritancePreview _formalInheritance;

        internal void BindFormalGrowth(GameApp app, CancellationToken lifetime)
        {
            _formalGrowthApp = app;
            _formalGrowthLifetime = lifetime;
            BindAwakeningStoneExchange();
        }

        internal void UnbindFormalGrowth()
        {
            UnbindAwakeningStoneExchange();
            _formalGrowthView?.Dispose();
            _formalGrowthView = null;
            _formalGrowthApp = null;
            _formalRebirth = null;
            _formalInheritance = null;
            _renderedFormalRebirth = null;
            _renderedFormalGrowth = null;
            _renderedFormalItems = null;
            _formalPotentialRules = _formalStratagemCatalog = _formalStratagemRecipes = _formalRankTables = _formalBonds = null;
            _formalGrowthHost?.RemoveFromHierarchy();
            _formalGrowthHost = null;
            _formalBondView?.RemoveFromHierarchy();
            _formalBondView = null;
            _formalTalentView?.RemoveFromHierarchy();
            _formalTalentView = null;
        }

        private async void RefreshFormalBondFormation()
        {
            var token = _formalGrowthLifetime;
            try
            {
                await _formalGrowthApp.Formation.RefreshAsync(token);
                if (!token.IsCancellationRequested && _activeDetailTab == GeneralDetailTab.Bond)
                {
                    _renderedFormalGrowth = null;
                    TryShowFormalGrowth();
                }
            }
            catch (OperationCanceledException) when (token.IsCancellationRequested) { }
            catch (Exception) { if (!token.IsCancellationRequested) _onToast?.Invoke("主线编队读取失败。"); }
        }

        private bool TryShowFormalGrowth()
        {
            if (_formalGrowthApp == null || _activeDetailTab is not (GeneralDetailTab.Gear or GeneralDetailTab.Jade
                or GeneralDetailTab.Seal or GeneralDetailTab.Rebirth or GeneralDetailTab.Potential or GeneralDetailTab.Talent or GeneralDetailTab.Bond)) return false;

            if (_activeDetailTab == GeneralDetailTab.Bond)
            {
                return TryShowFormalBondCustomView();
            }
            if (_activeDetailTab == GeneralDetailTab.Talent)
            {
                return TryShowFormalTalentCustomView();
            }

            if (_formalGrowthView == null)
            {
                _formalGrowthHost = new VisualElement { style = { flexGrow = 1 } };
                _formalGrowthView = HeroGrowthDetailView.TryMount(_formalGrowthHost);
                if (_formalGrowthView == null) return false;
                _formalGrowthView.SlotSelected += (slot, key) =>
                {
                    if (_activeDetailTab == GeneralDetailTab.Gear)
                    {
                        if (slot <= 5) _selectedGearSlot = slot - 1;
                        else _formalStratagemKey = key;
                    }
                    if (_activeDetailTab == GeneralDetailTab.Jade) _formalJadeSlot = slot;
                    if (_activeDetailTab == GeneralDetailTab.Talent)
                    {
                        _formalTalentBranch = key;
                        _formalTalentNode = slot;
                    }
                    if (_activeDetailTab == GeneralDetailTab.Rebirth)
                    {
                        _formalInheritanceOpen = slot != 1;
                        if (slot >= 3) _formalInheritanceTarget = int.Parse(key, CultureInfo.InvariantCulture);
                        _renderedFormalGrowth = null;
                    }
                    TryShowFormalGrowth();
                    if (_activeDetailTab == GeneralDetailTab.Gear && _selectedGearSlot == 4 &&
                        _formalGrowthApp.Growth.Store.Snapshot.RequiresItemRefresh)
                        SubmitFormalGrowth(new HeroGrowthIntent(6, HeroGrowthAction.LoadMore, 0, null, 0));
                };
                _formalGrowthView.ActionRequested += SubmitFormalGrowth;
                _formalGrowthView.BlockedActionClicked += msg => _onToast?.Invoke(msg);
                _formalGrowthView.RetryRequested += () =>
                {
                    _renderedFormalGrowth = null;
                    _formalGrowthView.ShowLoading("正在读取养成…");
                    _onOnlineHeroDetailOpened?.Invoke(_selectedGeneral);
                };
            }

            ShowCachedDynamicView(_formalGrowthHost);
            var snapshot = _formalGrowthApp.Growth.Store.Snapshot;
            var status = snapshot.Status;
            if (status?.Growth?.Hero?.GeneralId != _selectedGeneral.Id || status.Version != snapshot.Version)
            {
                _renderedFormalGrowth = null;
                _formalGrowthView.ShowLoading("正在读取养成…");
                return true;
            }

            int slot = _activeDetailTab switch
            {
                GeneralDetailTab.Jade => _formalJadeSlot,
                GeneralDetailTab.Talent => _formalTalentNode,
                _ => _selectedGearSlot + 1
            };
            var selected = _activeDetailTab == GeneralDetailTab.Talent ? _formalTalentBranch : _formalStratagemKey;
            if (_renderedFormalGrowth == status && _renderedFormalTab == _activeDetailTab &&
                _renderedFormalSlot == slot && _renderedFormalRebirth == _formalRebirth && _renderedFormalSelection == selected &&
                ReferenceEquals(_renderedFormalItems, snapshot.Items)) return true;

            var state = _activeDetailTab switch
            {
                GeneralDetailTab.Gear => _selectedGearSlot == 4 ? PresentFormalStratagem(status, snapshot) : PresentFormalEquipment(status),
                GeneralDetailTab.Jade => PresentFormalJade(status),
                GeneralDetailTab.Seal => PresentFormalSeal(status),
                GeneralDetailTab.Potential => PresentFormalPotential(status),
                GeneralDetailTab.Talent => PresentFormalTalent(status),
                GeneralDetailTab.Bond => PresentFormalBonds(status),
                _ => _formalInheritanceOpen ? PresentFormalInheritance(status) : PresentFormalRebirth(status)
            };
            _renderedFormalGrowth = status;
            _renderedFormalTab = _activeDetailTab;
            _renderedFormalSlot = slot;
            _renderedFormalRebirth = _formalRebirth;
            _renderedFormalSelection = selected;
            _renderedFormalItems = snapshot.Items;
            _formalGrowthView.Show(state);
            _formalGrowthView.SetPending(_formalGrowthPending);
            return true;
        }

        private async void SubmitFormalGrowth(HeroGrowthIntent intent)
        {
            if (_formalGrowthPending || _formalGrowthApp == null || _selectedGeneral == null) return;
            var app = _formalGrowthApp;
            var token = _formalGrowthLifetime;
            var snapshot = app.Growth.Store.Snapshot;
            var status = snapshot.Status;
            int heroId = _selectedGeneral.Id;
            if (token.IsCancellationRequested || status?.Growth?.Hero?.GeneralId != heroId || status.Version != snapshot.Version) return;
            _formalGrowthPending = true;
            _formalGrowthView?.SetPending(true);
            _formalTalentView?.SetPending(true);
            string errorText = null;
            try
            {
                if (intent.Action == HeroGrowthAction.PreviewRebirth)
                {
                    _formalRebirth = await app.Growth.PreviewRebirthAsync(heroId, token);
                    if (_formalRebirth.Version != status.Version)
                        await app.Growth.RefreshAsync(heroId, cancellationToken: token);
                }
                else if (intent.Action == HeroGrowthAction.PreviewInheritance)
                {
                    _formalInheritance = await app.Growth.PreviewInheritanceAsync(heroId, intent.TargetGeneralId, token);
                    _renderedFormalGrowth = null;
                    if (_formalInheritance.Version != status.Version)
                        await app.Growth.RefreshAsync(heroId, cancellationToken: token);
                }
                else if (intent.Action == HeroGrowthAction.LoadMore)
                {
                    await app.Growth.LoadMoreItemsAsync(token);
                }
                else
                {
                    if (intent.Action == HeroGrowthAction.Rebirth &&
                        (_formalRebirth?.Version != status.Version || _formalRebirth?.GeneralId != heroId)) return;
                    if (intent.Action == HeroGrowthAction.Inherit && (_formalInheritance?.CanSubmit != true ||
                        _formalInheritance.Version != status.Version || intent.ExpectedVersion != status.Version ||
                        _formalInheritance.Source?.GeneralId != heroId || _formalInheritance.Target?.GeneralId != intent.TargetGeneralId ||
                        intent.TargetGeneralId != _formalInheritanceTarget)) return;
                    var operation = MapFormalGrowthOperation(intent, heroId, status.Version);
                    await app.Growth.ApplyAsync(operation, cancellationToken: token);
                    _formalRebirth = null;
                    _formalInheritance = null;
                    await app.Inventory.RefreshAsync(token);
                    if (operation.GeneralId == 0) await app.Growth.RefreshAsync(heroId, cancellationToken: token);
                    if (intent.ModuleId == 6) await app.Growth.RefreshItemsAsync(token);
                    if (!token.IsCancellationRequested) _onToast?.Invoke("养成已生效。");
                }
            }
            catch (OperationCanceledException) when (token.IsCancellationRequested) { }
            catch (GameApiException error)
            {
                errorText = error.Message;
                if (error.Code == 42004)
                {
                    _formalRebirth = null;
                    _formalInheritance = null;
                    _onOnlineHeroDetailOpened?.Invoke(_selectedGeneral);
                }
            }
            catch (Exception) { errorText = "无法确认养成结果，请刷新后重试。"; }
            finally
            {
                _formalGrowthPending = false;
                if (!token.IsCancellationRequested)
                {
                    _formalGrowthView?.SetPending(false);
                    _formalTalentView?.SetPending(false);
                    if (errorText != null) _onToast?.Invoke(errorText);
                    var current = app.Growth.Store.Snapshot.Status;
                    if (current?.Growth?.Hero?.GeneralId == heroId)
                        ApplyServerHeroProgress(current.Growth.Hero, current.Growth.Account.Level, current.Growth.Account.ServerDay);
                    if (_currentLayer == GeneralsViewLayer.HeroDetail && _selectedGeneral?.Id == heroId)
                        TryShowFormalGrowth();
                }
            }
        }

        private static GrowthOperation MapFormalGrowthOperation(HeroGrowthIntent intent, int heroId, long version)
        {
            var action = intent.Action switch
            {
                HeroGrowthAction.Upgrade => GrowthAction.Upgrade,
                HeroGrowthAction.Promote => GrowthAction.Promote,
                HeroGrowthAction.Wash => GrowthAction.Wash,
                HeroGrowthAction.Accept => GrowthAction.Accept,
                HeroGrowthAction.Discard => GrowthAction.Discard,
                HeroGrowthAction.Switch => GrowthAction.Switch,
                HeroGrowthAction.Synthesize => GrowthAction.Synthesize,
                HeroGrowthAction.Materialize => GrowthAction.Materialize,
                HeroGrowthAction.Equip => GrowthAction.Equip,
                HeroGrowthAction.Unequip => GrowthAction.Unequip,
                HeroGrowthAction.Rebirth => GrowthAction.Rebirth,
                HeroGrowthAction.Inherit => GrowthAction.Inherit,
                _ => throw new ArgumentException("养成操作不可用。")
            };
            string slot = intent.ModuleId switch
            {
                7 or 8 or 9 => FormalEquipmentSlots[intent.Slot - 1],
                5 or 10 => intent.Slot.ToString(CultureInfo.InvariantCulture),
                _ => null
            };
            int owner = intent.ModuleId == 6 && (intent.Action is HeroGrowthAction.Synthesize or HeroGrowthAction.Materialize) ? 0 : heroId;
            return new GrowthOperation(action, version, intent.ModuleId, owner, targetGeneralId: intent.TargetGeneralId, targetRank: intent.TargetRank,
                key: intent.Key, slot: slot, itemId: intent.ItemId, instanceId: intent.InstanceId,
                count: intent.Action == HeroGrowthAction.Wash ? intent.Count : 0,
                choice: intent.Action == HeroGrowthAction.Accept ? intent.Count : 0);
        }

        private string OpeningDayLock(AccountGrowth account, int moduleId) =>
            _formalGrowthApp.Config.GrowthModules.TryGetValue(moduleId, out var rule) && account.ServerDay < rule.UnlockDay
                ? $"开服第 {rule.UnlockDay} 日开放" : null;

        private HeroGrowthActionView FormalAction(AccountGrowth account, int moduleId, HeroGrowthAction action,
            string name, int slot = 0, string key = null, int count = 0, string locked = null, bool confirm = false,
            IReadOnlyList<PlayerHubReward> costs = null)
        {
            locked = OpeningDayLock(account, moduleId) ?? locked;
            return new HeroGrowthActionView
            {
                Intent = new HeroGrowthIntent(moduleId, action, slot, key, count), Name = name,
                CanExecute = locked == null, LockReason = locked, RequiresConfirmation = confirm, Costs = costs
            };
        }
    }
}
