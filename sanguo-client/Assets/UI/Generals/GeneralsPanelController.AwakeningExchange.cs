using System;
using Sanguo.Domains.Growth;
using Sanguo.Domains.Inventory;
using Sanguo.Network;

namespace Sanguo.UI
{
    public sealed partial class GeneralsPanelController
    {
        private AwakeningStoneExchangeView _awakeningStoneExchange;
        private string _awakeningExchangeMaterial;
        private long _awakeningExchangeCost;
        private long _awakeningExchangeReward;

        private void BindAwakeningStoneExchange()
        {
            _awakeningStoneExchange = AwakeningStoneExchangeView.TryBind(_root, SubmitAwakeningStoneExchange);
            if (_awakeningStoneExchange == null) return;

            var recipe = _formalGrowthApp.Config.GetTable("hero_growth")["awakening"]?["free_exchange"];
            _awakeningExchangeMaterial = (string)recipe?["input"]?["item_id"];
            _awakeningExchangeCost = (long?)recipe?["input"]?["quantity"] ?? 0;
            _awakeningExchangeReward = (long?)recipe?["output"]?["quantity"] ?? 0;
            _formalGrowthApp.Growth.Store.Changed += OnAwakeningGrowthChanged;
            _formalGrowthApp.Inventory.Store.Changed += OnAwakeningInventoryChanged;
            RefreshAwakeningStoneExchange();
        }

        private void UnbindAwakeningStoneExchange()
        {
            if (_awakeningStoneExchange == null) return;
            _formalGrowthApp.Growth.Store.Changed -= OnAwakeningGrowthChanged;
            _formalGrowthApp.Inventory.Store.Changed -= OnAwakeningInventoryChanged;
            _awakeningStoneExchange.Dispose();
            _awakeningStoneExchange = null;
        }

        private void OnAwakeningGrowthChanged(GrowthSnapshot _) => RefreshAwakeningStoneExchange();
        private void OnAwakeningInventoryChanged(InventorySnapshot _) => RefreshAwakeningStoneExchange();

        private void RefreshAwakeningStoneExchange() => _awakeningStoneExchange?.Show(ReadAwakeningStoneExchange());

        private AwakeningStoneExchangeState? ReadAwakeningStoneExchange()
        {
            if (_formalGrowthApp == null || _formalGrowthLifetime.IsCancellationRequested ||
                _currentLayer != GeneralsViewLayer.HeroDetail || _activeDetailTab != GeneralDetailTab.Awaken ||
                _selectedGeneral == null || string.IsNullOrEmpty(_awakeningExchangeMaterial) ||
                _awakeningExchangeCost <= 0 || _awakeningExchangeReward <= 0) return null;

            var growth = _formalGrowthApp.Growth.Store.Snapshot;
            var inventory = _formalGrowthApp.Inventory.Store.Snapshot;
            if (growth.RequiresStatusRefresh || inventory.RequiresRefresh ||
                growth.Status?.Growth?.Hero?.GeneralId != _selectedGeneral.Id) return null;

            return new AwakeningStoneExchangeState(_selectedGeneral.Id, growth.Version, _awakeningExchangeCost,
                _awakeningExchangeReward, inventory.QuantityOf(_awakeningExchangeMaterial), _formalGrowthPending || _onlineUpgradePending);
        }

        private async void SubmitAwakeningStoneExchange(AwakeningStoneExchangeState quote)
        {
            var current = ReadAwakeningStoneExchange();
            if (current != quote || quote.Pending || quote.PillBalance < quote.PillCost)
            {
                _awakeningStoneExchange?.Show(null);
                RefreshAwakeningStoneExchange();
                return;
            }

            var app = _formalGrowthApp;
            var token = _formalGrowthLifetime;
            var requestId = app.NewRequestId();
            var operation = new GrowthOperation(GrowthAction.Exchange, quote.ExpectedVersion, 3, quote.GeneralId,
                ingredients: new[] { new GrowthIngredient(_awakeningExchangeMaterial, 1) });
            _formalGrowthPending = true;
            SetOnlineUpgradePending(true);
            try
            {
                await app.Growth.ApplyAsync(operation, requestId, token);
                await app.Inventory.RefreshAsync(token);
                if (!token.IsCancellationRequested) _onToast?.Invoke($"已兑换无双石 ×{quote.StoneReward}。");
            }
            catch (OperationCanceledException) when (token.IsCancellationRequested) { }
            catch (GameApiException error)
            {
                if (error.Code == 42004) _onOnlineHeroDetailOpened?.Invoke(_selectedGeneral);
                if (!token.IsCancellationRequested) _onToast?.Invoke(error.Message);
            }
            catch (Exception)
            {
                if (!token.IsCancellationRequested) _onToast?.Invoke("请重新打开武将详情核对兑换结果。");
            }
            finally
            {
                _formalGrowthPending = false;
                SetOnlineUpgradePending(false);
            }
        }
    }
}
