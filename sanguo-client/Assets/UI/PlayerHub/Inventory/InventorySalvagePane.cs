using System;
using System.Collections.Generic;
using System.Text;
using Sanguo.UI.PlayerHub;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Inventory
{
    public readonly struct InventorySalvageIntent
    {
        public string ItemId { get; }
        public long Quantity { get; }

        public InventorySalvageIntent(string itemId, long quantity)
        {
            ItemId = itemId;
            Quantity = quantity;
        }
    }

    internal sealed class InventorySalvagePane : VisualElement, IDisposable
    {
        private readonly struct ValidMaterial
        {
            public readonly string Name;
            public readonly long PerItemQuantity;

            public ValidMaterial(string name, long perItemQuantity)
            {
                Name = name;
                PerItemQuantity = perItemQuantity;
            }
        }

        private readonly Label _heldLabel;
        private readonly LongField _quantityField;
        private readonly Label _yieldLabel;
        private readonly Label _statusLabel;
        private readonly Button _previewButton;
        private readonly VisualElement _confirmContainer;
        private readonly Label _confirmPromptLabel;
        private readonly Button _confirmButton;
        private readonly Button _cancelButton;

        private readonly List<ValidMaterial> _recipe = new List<ValidMaterial>();
        private readonly List<ValidMaterial> _scratchRecipe = new List<ValidMaterial>();
        private readonly StringBuilder _builder = new StringBuilder(128);

        private bool _disposed;
        private bool _hasValidItem;
        private string _itemId;
        private string _itemDisplayName;
        private long _ownedQuantity;
        private long _selectedQuantity = 1L;
        private bool _pending;
        private bool _awaitingConfirm;
        private bool _hasOverflow;

        public event Action<InventorySalvageIntent> Requested;

        public InventorySalvagePane()
        {
            name = "inventorySalvagePane";
            AddToClassList("player-hub-section");
            AddToClassList("player-hub-salvage");
            style.display = DisplayStyle.None;

            Label titleLabel = new Label("物品熔炼");
            titleLabel.AddToClassList("player-hub-section-title");
            Add(titleLabel);

            _heldLabel = new Label();
            _heldLabel.AddToClassList("player-hub-meta");
            Add(_heldLabel);

            VisualElement inputRow = new VisualElement();
            inputRow.AddToClassList("player-hub-row");

            _quantityField = new LongField("熔炼数量")
            {
                name = "inventorySalvageQuantity",
                value = 1L
            };
            _quantityField.AddToClassList("player-hub-field");
            _quantityField.RegisterValueChangedCallback(OnQuantityChanged);
            inputRow.Add(_quantityField);

            _previewButton = new Button
            {
                name = "inventorySalvagePreview",
                text = "熔炼"
            };
            _previewButton.AddToClassList("player-hub-button");
            _previewButton.AddToClassList("player-hub-button--primary");
            _previewButton.clicked += OnPreviewClicked;
            inputRow.Add(_previewButton);

            Add(inputRow);

            _yieldLabel = new Label();
            _yieldLabel.AddToClassList("player-hub-body");
            Add(_yieldLabel);

            _statusLabel = new Label();
            _statusLabel.AddToClassList("player-hub-meta");
            _statusLabel.style.display = DisplayStyle.None;
            Add(_statusLabel);

            _confirmContainer = new VisualElement();
            _confirmContainer.AddToClassList("player-hub-confirm");
            _confirmContainer.style.display = DisplayStyle.None;

            _confirmPromptLabel = new Label();
            _confirmPromptLabel.AddToClassList("player-hub-body");
            _confirmContainer.Add(_confirmPromptLabel);

            VisualElement confirmActions = new VisualElement();
            confirmActions.AddToClassList("player-hub-actions");

            _confirmButton = new Button
            {
                name = "inventorySalvageConfirm",
                text = "确认熔炼"
            };
            _confirmButton.AddToClassList("player-hub-button");
            _confirmButton.AddToClassList("player-hub-button--primary");
            _confirmButton.clicked += OnConfirmClicked;
            confirmActions.Add(_confirmButton);

            _cancelButton = new Button
            {
                name = "inventorySalvageCancel",
                text = "取消"
            };
            _cancelButton.AddToClassList("player-hub-button");
            _cancelButton.AddToClassList("player-hub-button--secondary");
            _cancelButton.clicked += OnCancelClicked;
            confirmActions.Add(_cancelButton);

            _confirmContainer.Add(confirmActions);
            Add(_confirmContainer);
        }

        public void Show(InventoryItemView item, bool pending)
        {
            if (_disposed)
            {
                return;
            }

            if (ReferenceEquals(item, null) || !item.CanSalvage || string.IsNullOrWhiteSpace(item.ItemId))
            {
                HideAndReset();
                return;
            }

            long owned = item.Quantity;
            if (owned <= 0L)
            {
                HideAndReset();
                return;
            }

            _scratchRecipe.Clear();
            IReadOnlyList<PlayerHubReward> rawRecipe = item.SalvagePerItem;
            if (rawRecipe != null)
            {
                for (int i = 0; i < rawRecipe.Count; i++)
                {
                    PlayerHubReward reward = rawRecipe[i];
                    long perItem = reward.Quantity;
                    if (perItem <= 0L || string.IsNullOrWhiteSpace(reward.Name))
                    {
                        continue;
                    }

                    _scratchRecipe.Add(new ValidMaterial(reward.Name, perItem));
                }
            }

            if (_scratchRecipe.Count == 0)
            {
                HideAndReset();
                return;
            }

            bool itemChanged = !_hasValidItem || !string.Equals(_itemId, item.ItemId, StringComparison.Ordinal);
            bool recipeChanged = !_hasValidItem || !RecipesEqual(_recipe, _scratchRecipe);
            bool ownedChanged = !_hasValidItem || _ownedQuantity != owned;
            bool pendingChanged = !_hasValidItem || _pending != pending;

            long previousQuantity = _selectedQuantity;

            _hasValidItem = true;
            _itemId = item.ItemId;
            _itemDisplayName = string.IsNullOrWhiteSpace(item.Name) ? "当前物品" : item.Name;
            _ownedQuantity = owned;
            _pending = pending;

            _recipe.Clear();
            _recipe.AddRange(_scratchRecipe);
            _scratchRecipe.Clear();

            _selectedQuantity = itemChanged ? 1L : ClampQuantity(_selectedQuantity, _ownedQuantity);
            bool quantityChanged = previousQuantity != _selectedQuantity;

            if (itemChanged || recipeChanged || ownedChanged || pendingChanged || quantityChanged || _pending)
            {
                _awaitingConfirm = false;
            }

            style.display = DisplayStyle.Flex;
            _heldLabel.text = "当前持有：" + _ownedQuantity;
            _quantityField.SetValueWithoutNotify(_selectedQuantity);
            RefreshCalculatedState();
        }

        public void Dispose()
        {
            if (_disposed)
            {
                return;
            }

            _disposed = true;
            _quantityField.UnregisterValueChangedCallback(OnQuantityChanged);
            _previewButton.clicked -= OnPreviewClicked;
            _confirmButton.clicked -= OnConfirmClicked;
            _cancelButton.clicked -= OnCancelClicked;
            Requested = null;
            _recipe.Clear();
            _scratchRecipe.Clear();
            _builder.Clear();
        }

        private void OnQuantityChanged(ChangeEvent<long> evt)
        {
            if (_disposed || !_hasValidItem)
            {
                return;
            }

            if (_pending)
            {
                _quantityField.SetValueWithoutNotify(_selectedQuantity);
                return;
            }

            long clamped = ClampQuantity(evt.newValue, _ownedQuantity);
            if (clamped != evt.newValue)
            {
                _quantityField.SetValueWithoutNotify(clamped);
            }

            _selectedQuantity = clamped;
            _awaitingConfirm = false;
            RefreshCalculatedState();
        }

        private void OnPreviewClicked()
        {
            if (_disposed || !_hasValidItem || _pending)
            {
                return;
            }

            long clamped = ClampQuantity(_quantityField.value, _ownedQuantity);
            if (clamped != _selectedQuantity || clamped != _quantityField.value)
            {
                _selectedQuantity = clamped;
                _quantityField.SetValueWithoutNotify(_selectedQuantity);
            }

            if (!TryBuildYieldSummary(_selectedQuantity, out _))
            {
                _awaitingConfirm = false;
                RefreshCalculatedState();
                return;
            }

            _awaitingConfirm = true;
            RefreshCalculatedState();
        }

        private void OnConfirmClicked()
        {
            if (_disposed || !_hasValidItem || _pending || !_awaitingConfirm)
            {
                return;
            }

            long quantity = ClampQuantity(_selectedQuantity, _ownedQuantity);
            if (quantity != _selectedQuantity || !TryBuildYieldSummary(quantity, out _))
            {
                _selectedQuantity = quantity;
                _quantityField.SetValueWithoutNotify(_selectedQuantity);
                _awaitingConfirm = false;
                RefreshCalculatedState();
                return;
            }

            InventorySalvageIntent intent = new InventorySalvageIntent(_itemId, quantity);
            _awaitingConfirm = false;
            RefreshCalculatedState();
            Requested?.Invoke(intent);
        }

        private void OnCancelClicked()
        {
            if (_disposed || !_hasValidItem || _pending)
            {
                return;
            }

            _awaitingConfirm = false;
            RefreshCalculatedState();
        }

        private void HideAndReset()
        {
            _hasValidItem = false;
            _itemId = null;
            _itemDisplayName = null;
            _ownedQuantity = 0L;
            _selectedQuantity = 1L;
            _pending = false;
            _awaitingConfirm = false;
            _hasOverflow = false;
            _recipe.Clear();
            _scratchRecipe.Clear();

            style.display = DisplayStyle.None;
            _heldLabel.text = string.Empty;
            _yieldLabel.text = string.Empty;
            _statusLabel.text = string.Empty;
            _statusLabel.style.display = DisplayStyle.None;
            _confirmPromptLabel.text = string.Empty;
            _confirmContainer.style.display = DisplayStyle.None;
            _quantityField.SetValueWithoutNotify(1L);
            _quantityField.SetEnabled(false);
            _previewButton.SetEnabled(false);
            _confirmButton.SetEnabled(false);
            _cancelButton.SetEnabled(false);
        }

        private void RefreshCalculatedState()
        {
            bool yieldValid = TryBuildYieldSummary(_selectedQuantity, out string yieldSummary);
            _hasOverflow = !yieldValid;

            if (_hasOverflow)
            {
                _awaitingConfirm = false;
                _yieldLabel.text = "预计获得：数量溢出";
                _statusLabel.text = "产出超出上限，请减少熔炼数量。";
                _statusLabel.style.display = DisplayStyle.Flex;
            }
            else
            {
                _yieldLabel.text = "预计获得：" + yieldSummary;
                if (_pending)
                {
                    _statusLabel.text = "熔炼处理中…";
                    _statusLabel.style.display = DisplayStyle.Flex;
                }
                else
                {
                    _statusLabel.text = string.Empty;
                    _statusLabel.style.display = DisplayStyle.None;
                }
            }

            bool canInteract = _hasValidItem && !_pending;
            bool canProceed = canInteract && !_hasOverflow && _selectedQuantity >= 1L && _selectedQuantity <= _ownedQuantity;
            bool showConfirm = canProceed && _awaitingConfirm;

            _quantityField.SetEnabled(canInteract);
            _previewButton.SetEnabled(canProceed);
            _confirmContainer.style.display = showConfirm ? DisplayStyle.Flex : DisplayStyle.None;
            _confirmButton.SetEnabled(showConfirm);
            _cancelButton.SetEnabled(showConfirm);

            if (showConfirm)
            {
                _confirmPromptLabel.text = "确认熔炼 " + _selectedQuantity + " 个" + _itemDisplayName + "？预计获得：" + yieldSummary;
            }
            else
            {
                _confirmPromptLabel.text = string.Empty;
            }
        }

        private bool TryBuildYieldSummary(long quantity, out string summary)
        {
            if (quantity <= 0L || _recipe.Count == 0)
            {
                summary = string.Empty;
                return false;
            }

            _builder.Clear();
            try
            {
                for (int i = 0; i < _recipe.Count; i++)
                {
                    ValidMaterial entry = _recipe[i];
                    long total = checked(entry.PerItemQuantity * quantity);
                    if (i > 0)
                    {
                        _builder.Append("、");
                    }

                    _builder.Append(entry.Name);
                    _builder.Append(" × ");
                    _builder.Append(total);
                }

                summary = _builder.ToString();
                return true;
            }
            catch (OverflowException)
            {
                _builder.Clear();
                summary = string.Empty;
                return false;
            }
        }

        private static long ClampQuantity(long value, long owned)
        {
            if (owned <= 1L || value < 1L)
            {
                return 1L;
            }

            return value > owned ? owned : value;
        }

        private static bool RecipesEqual(List<ValidMaterial> left, List<ValidMaterial> right)
        {
            if (left.Count != right.Count)
            {
                return false;
            }

            for (int i = 0; i < left.Count; i++)
            {
                if (left[i].PerItemQuantity != right[i].PerItemQuantity
                    || !string.Equals(left[i].Name, right[i].Name, StringComparison.Ordinal))
                {
                    return false;
                }
            }

            return true;
        }
    }
}
