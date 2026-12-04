using System;
using UnityEngine.UIElements;

namespace Sanguo.UI
{
    internal readonly struct AwakeningStoneExchangeState : IEquatable<AwakeningStoneExchangeState>
    {
        public AwakeningStoneExchangeState(
            int generalId,
            long expectedVersion,
            long pillCost,
            long stoneReward,
            long pillBalance,
            bool pending)
        {
            GeneralId = generalId;
            ExpectedVersion = expectedVersion;
            PillCost = pillCost;
            StoneReward = stoneReward;
            PillBalance = pillBalance;
            Pending = pending;
        }

        public int GeneralId { get; }
        public long ExpectedVersion { get; }
        public long PillCost { get; }
        public long StoneReward { get; }
        public long PillBalance { get; }
        public bool Pending { get; }

        public bool Equals(AwakeningStoneExchangeState other)
        {
            return GeneralId == other.GeneralId
                && ExpectedVersion == other.ExpectedVersion
                && PillCost == other.PillCost
                && StoneReward == other.StoneReward
                && PillBalance == other.PillBalance
                && Pending == other.Pending;
        }

        public override bool Equals(object obj)
        {
            return obj is AwakeningStoneExchangeState other && Equals(other);
        }

        public override int GetHashCode()
        {
            unchecked
            {
                var hash = GeneralId;
                hash = (hash * 397) ^ ExpectedVersion.GetHashCode();
                hash = (hash * 397) ^ PillCost.GetHashCode();
                hash = (hash * 397) ^ StoneReward.GetHashCode();
                hash = (hash * 397) ^ PillBalance.GetHashCode();
                hash = (hash * 397) ^ Pending.GetHashCode();
                return hash;
            }
        }

        public static bool operator ==(AwakeningStoneExchangeState left, AwakeningStoneExchangeState right)
        {
            return left.Equals(right);
        }

        public static bool operator !=(AwakeningStoneExchangeState left, AwakeningStoneExchangeState right)
        {
            return !left.Equals(right);
        }
    }

    internal sealed class AwakeningStoneExchangeView : IDisposable
    {
        private const string HiddenClass = "sg-hidden";
        private const string ExchangeButtonName = "btnAwakenStoneExchange";
        private const string ConfirmButtonName = "btnConfirmAwakenStoneExchange";
        private const string CancelButtonName = "btnCancelAwakenStoneExchange";
        private const string QuoteLabelName = "awakenStoneExchangeQuote";

        private readonly Button _exchangeButton;
        private readonly Button _confirmButton;
        private readonly Button _cancelButton;
        private readonly Label _quoteLabel;
        private readonly Action<AwakeningStoneExchangeState> _onConfirmed;

        private AwakeningStoneExchangeState? _state;
        private bool _confirming;
        private bool _submittedInRound;
        private bool _disposed;

        private AwakeningStoneExchangeView(
            Button exchangeButton,
            Button confirmButton,
            Button cancelButton,
            Label quoteLabel,
            Action<AwakeningStoneExchangeState> onConfirmed)
        {
            _exchangeButton = exchangeButton;
            _confirmButton = confirmButton;
            _cancelButton = cancelButton;
            _quoteLabel = quoteLabel;
            _onConfirmed = onConfirmed;

            _exchangeButton.clicked += OnExchangeClicked;
            _confirmButton.clicked += OnConfirmClicked;
            _cancelButton.clicked += OnCancelClicked;

            HideAll();
        }

        public static AwakeningStoneExchangeView TryBind(
            VisualElement root,
            Action<AwakeningStoneExchangeState> onConfirmed)
        {
            if (root == null)
            {
                return null;
            }

            var exchangeButton = root.Q<Button>(ExchangeButtonName);
            var confirmButton = root.Q<Button>(ConfirmButtonName);
            var cancelButton = root.Q<Button>(CancelButtonName);
            var quoteLabel = root.Q<Label>(QuoteLabelName);
            if (exchangeButton == null || confirmButton == null || cancelButton == null || quoteLabel == null)
            {
                return null;
            }

            return new AwakeningStoneExchangeView(
                exchangeButton,
                confirmButton,
                cancelButton,
                quoteLabel,
                onConfirmed);
        }

        public void Show(AwakeningStoneExchangeState? state)
        {
            if (_disposed)
            {
                return;
            }

            if (!state.HasValue || !IsDisplayable(state.Value))
            {
                _state = null;
                _confirming = false;
                _submittedInRound = false;
                HideAll();
                return;
            }

            var next = state.Value;
            var stateChanged = !_state.HasValue || !_state.Value.Equals(next);
            _state = next;

            if (stateChanged)
            {
                _confirming = false;
                _submittedInRound = false;
            }
            else if (!CanSubmit(next))
            {
                _confirming = false;
            }

            Render();
        }

        public void CancelConfirmation()
        {
            if (_disposed || !_confirming)
            {
                return;
            }

            _confirming = false;
            if (_state.HasValue && IsDisplayable(_state.Value))
            {
                Render();
            }
            else
            {
                HideAll();
            }
        }

        public void Dispose()
        {
            if (_disposed)
            {
                return;
            }

            _disposed = true;
            _exchangeButton.clicked -= OnExchangeClicked;
            _confirmButton.clicked -= OnConfirmClicked;
            _cancelButton.clicked -= OnCancelClicked;

            _state = null;
            _confirming = false;
            _submittedInRound = false;
            HideAll();
        }

        private void OnExchangeClicked()
        {
            if (_disposed || _confirming || _submittedInRound || !_state.HasValue)
            {
                return;
            }

            if (!CanSubmit(_state.Value))
            {
                return;
            }

            _confirming = true;
            Render();
        }

        private void OnConfirmClicked()
        {
            if (_disposed || !_confirming || _submittedInRound || !_state.HasValue)
            {
                return;
            }

            var current = _state.Value;
            if (!CanSubmit(current))
            {
                _confirming = false;
                Render();
                return;
            }

            _confirming = false;
            _submittedInRound = true;
            Render();
            _onConfirmed?.Invoke(current);
        }

        private void OnCancelClicked()
        {
            CancelConfirmation();
        }

        private void Render()
        {
            if (!_state.HasValue || !IsDisplayable(_state.Value))
            {
                HideAll();
                return;
            }

            var state = _state.Value;
            var canSubmit = CanSubmit(state) && !_submittedInRound;
            var confirming = _confirming && canSubmit;
            _confirming = confirming;

            _quoteLabel.text = FormatQuote(state, confirming, _submittedInRound);
            _quoteLabel.EnableInClassList(HiddenClass, false);

            _exchangeButton.EnableInClassList(HiddenClass, confirming);
            _exchangeButton.SetEnabled(!confirming && canSubmit);

            _confirmButton.EnableInClassList(HiddenClass, !confirming);
            _confirmButton.SetEnabled(confirming);

            _cancelButton.EnableInClassList(HiddenClass, !confirming);
            _cancelButton.SetEnabled(confirming);
        }

        private void HideAll()
        {
            _quoteLabel.text = string.Empty;
            _quoteLabel.EnableInClassList(HiddenClass, true);

            _exchangeButton.EnableInClassList(HiddenClass, true);
            _exchangeButton.SetEnabled(false);

            _confirmButton.EnableInClassList(HiddenClass, true);
            _confirmButton.SetEnabled(false);

            _cancelButton.EnableInClassList(HiddenClass, true);
            _cancelButton.SetEnabled(false);
        }

        private static bool IsDisplayable(AwakeningStoneExchangeState state)
        {
            return state.PillCost > 0 && state.StoneReward > 0;
        }

        private static bool CanSubmit(AwakeningStoneExchangeState state)
        {
            return IsDisplayable(state) && !state.Pending && state.PillBalance >= state.PillCost;
        }

        private static string FormatQuote(AwakeningStoneExchangeState state, bool confirming, bool submittedInRound)
        {
            if (confirming)
            {
                return $"确认消耗 {state.PillCost} 突破丹 → {state.StoneReward} 无双石（拥有 {state.PillBalance}）";
            }

            if (state.Pending || submittedInRound)
            {
                return $"{state.PillCost} 突破丹 → {state.StoneReward} 无双石（拥有 {state.PillBalance}，兑换中…）";
            }

            if (state.PillBalance < state.PillCost)
            {
                return $"{state.PillCost} 突破丹 → {state.StoneReward} 无双石（拥有 {state.PillBalance}，不足）";
            }

            return $"{state.PillCost} 突破丹 → {state.StoneReward} 无双石（拥有 {state.PillBalance}）";
        }
    }
}
