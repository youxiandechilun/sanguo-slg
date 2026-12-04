using System;
using System.Collections.Generic;
using UnityEngine;
using UnityEngine.UIElements;
using Sanguo.UI.PlayerHub;

namespace Sanguo.UI.PlayerHub.Inventory
{
    public sealed class InventoryInstanceSalvageRow
    {
        public string InstanceId { get; set; }
        public string ItemId { get; set; }
        public string Name { get; set; }
        public string SlotLabel { get; set; }
        public string QualityLabel { get; set; }
        public string SourceText { get; set; }
        public string LockReason { get; set; }
        public int Enhance { get; set; }
        public int Refine { get; set; }
        public bool CanSalvage { get; set; }
    }

    public sealed class InventoryInstanceSalvageViewState
    {
        public IReadOnlyList<InventoryInstanceSalvageRow> Items { get; set; }
        public bool HasMore { get; set; }
    }

    public sealed class InventoryInstanceSalvageReceipt
    {
        public string InstanceId { get; set; }
        public string ItemId { get; set; }
        public string Name { get; set; }
        public IReadOnlyList<PlayerHubReward> BaseRewards { get; set; }
        public IReadOnlyList<PlayerHubReward> RefundedMaterials { get; set; }
    }

    public sealed class InventoryInstanceSalvagePanel : IDisposable
    {
        private const string StyleSheetResource = "SanguoInventoryInstanceSalvage";
        private const float FixedRowHeight = 60f;

        private sealed class RowElements
        {
            public Label NameLabel;
            public Label MetaLabel;
            public Label StatusLabel;
        }

        private readonly PlayerHubShell _shell;
        private readonly VisualElement _root;
        private readonly ListView _listView;
        private readonly Label _emptyListLabel;
        private readonly Button _loadMoreButton;
        private readonly VisualElement _detailEmptyBox;
        private readonly VisualElement _detailContent;
        private readonly Label _detailNameLabel;
        private readonly Label _instanceIdLabel;
        private readonly Label _itemIdLabel;
        private readonly Label _slotQualityLabel;
        private readonly Label _levelLabel;
        private readonly VisualElement _sourceRow;
        private readonly Label _sourceLabel;
        private readonly Label _lockReasonLabel;
        private readonly Button _reviewButton;
        private readonly VisualElement _confirmBox;
        private readonly Label _confirmTextLabel;
        private readonly Button _confirmButton;
        private readonly Button _cancelButton;
        private readonly VisualElement _receiptBox;
        private readonly Label _receiptHeaderLabel;
        private readonly VisualElement _baseRewardsBox;
        private readonly VisualElement _refundedMaterialsBox;
        private readonly List<InventoryInstanceSalvageRow> _items = new List<InventoryInstanceSalvageRow>();

        private bool _hasMore;
        private bool _pending;
        private bool _awaitingSalvageAck;
        private bool _suppressSelection;
        private bool _disposed;
        private string _selectedInstanceId;
        private string _confirmInstanceId;

        public event Action<string> SalvageRequested;
        public event Action LoadMoreRequested;
        public event Action RetryRequested;
        public event Action CloseRequested;

        public static InventoryInstanceSalvagePanel TryMount(VisualElement host)
        {
            if (host == null) return null;
            var shell = PlayerHubShell.TryMount(host, "实例熔炼");
            return shell == null ? null : new InventoryInstanceSalvagePanel(shell);
        }

        private InventoryInstanceSalvagePanel(PlayerHubShell shell)
        {
            _shell = shell;
            _root = new VisualElement { name = "inventoryInstanceSalvageRoot" };
            _root.AddToClassList("sanguo-salvage-root");
            var sheet = Resources.Load<StyleSheet>(StyleSheetResource);
            if (sheet != null) _root.styleSheets.Add(sheet);

            var notice = new Label("仅处理装备实例。模板堆叠熔炼仍在行囊。");
            notice.AddToClassList("sanguo-salvage-notice");
            _root.Add(notice);

            var columns = new VisualElement();
            columns.AddToClassList("sanguo-salvage-columns");
            _root.Add(columns);

            var leftCol = new VisualElement();
            leftCol.AddToClassList("sanguo-salvage-left");
            columns.Add(leftCol);

            _emptyListLabel = new Label("暂无可查看的装备实例");
            _emptyListLabel.AddToClassList("sanguo-salvage-empty");
            leftCol.Add(_emptyListLabel);

            _listView = new ListView
            {
                name = "inventoryInstanceSalvageList",
                selectionType = SelectionType.Single,
                fixedItemHeight = FixedRowHeight,
                virtualizationMethod = CollectionVirtualizationMethod.FixedHeight,
                makeItem = MakeRowItem,
                bindItem = BindRowItem,
                unbindItem = UnbindRowItem,
                itemsSource = _items
            };
            _listView.AddToClassList("sanguo-salvage-list");
            _listView.selectionChanged += OnSelectionChanged;
            leftCol.Add(_listView);

            _loadMoreButton = new Button(OnLoadMoreClicked)
            {
                name = "inventoryInstanceSalvageLoadMore",
                text = "加载更多实例"
            };
            _loadMoreButton.AddToClassList("sanguo-salvage-btn");
            _loadMoreButton.AddToClassList("sanguo-salvage-load-more");
            _loadMoreButton.style.display = DisplayStyle.None;
            leftCol.Add(_loadMoreButton);

            var rightScroll = new ScrollView(ScrollViewMode.Vertical);
            rightScroll.AddToClassList("sanguo-salvage-right");
            columns.Add(rightScroll);

            _detailEmptyBox = new VisualElement();
            _detailEmptyBox.AddToClassList("sanguo-salvage-card");
            var emptyDetailText = new Label("请从左侧选择一件装备实例查看详情。");
            emptyDetailText.AddToClassList("sanguo-salvage-muted");
            _detailEmptyBox.Add(emptyDetailText);
            rightScroll.Add(_detailEmptyBox);

            _detailContent = new VisualElement();
            _detailContent.AddToClassList("sanguo-salvage-card");
            _detailContent.style.display = DisplayStyle.None;
            rightScroll.Add(_detailContent);

            _detailNameLabel = new Label();
            _detailNameLabel.AddToClassList("sanguo-salvage-title");
            _detailContent.Add(_detailNameLabel);

            _detailContent.Add(CreateMetaRow("实例编号", out _instanceIdLabel, "inventoryInstanceSalvageInstanceId", "sanguo-salvage-id"));
            _detailContent.Add(CreateMetaRow("模板编号", out _itemIdLabel, null, "sanguo-salvage-val"));
            _detailContent.Add(CreateMetaRow("部位品阶", out _slotQualityLabel, null, "sanguo-salvage-val"));
            _detailContent.Add(CreateMetaRow("锻造精炼", out _levelLabel, null, "sanguo-salvage-val"));
            _sourceRow = CreateMetaRow("获取来源", out _sourceLabel, null, "sanguo-salvage-val");
            _sourceRow.style.display = DisplayStyle.None;
            _detailContent.Add(_sourceRow);

            _lockReasonLabel = new Label();
            _lockReasonLabel.AddToClassList("sanguo-salvage-lock");
            _lockReasonLabel.style.display = DisplayStyle.None;
            _detailContent.Add(_lockReasonLabel);

            _reviewButton = new Button(OnReviewClicked)
            {
                name = "inventoryInstanceSalvageReview",
                text = "审阅熔炼"
            };
            _reviewButton.AddToClassList("sanguo-salvage-btn");
            _reviewButton.AddToClassList("sanguo-salvage-btn-primary");
            _detailContent.Add(_reviewButton);

            _confirmBox = new VisualElement();
            _confirmBox.AddToClassList("sanguo-salvage-confirm");
            _confirmBox.style.display = DisplayStyle.None;
            _detailContent.Add(_confirmBox);

            _confirmTextLabel = new Label();
            _confirmTextLabel.AddToClassList("sanguo-salvage-confirm-text");
            _confirmBox.Add(_confirmTextLabel);

            var confirmActions = new VisualElement();
            confirmActions.AddToClassList("sanguo-salvage-actions");
            _confirmBox.Add(confirmActions);

            _confirmButton = new Button(OnConfirmClicked)
            {
                name = "inventoryInstanceSalvageConfirm",
                text = "确认熔炼"
            };
            _confirmButton.AddToClassList("sanguo-salvage-btn");
            _confirmButton.AddToClassList("sanguo-salvage-btn-danger");
            confirmActions.Add(_confirmButton);

            _cancelButton = new Button(OnCancelClicked)
            {
                name = "inventoryInstanceSalvageCancel",
                text = "取消"
            };
            _cancelButton.AddToClassList("sanguo-salvage-btn");
            confirmActions.Add(_cancelButton);

            _receiptBox = new VisualElement { name = "inventoryInstanceSalvageReceipt" };
            _receiptBox.AddToClassList("sanguo-salvage-card");
            _receiptBox.AddToClassList("sanguo-salvage-receipt");
            _receiptBox.style.display = DisplayStyle.None;
            rightScroll.Add(_receiptBox);

            var receiptTitle = new Label("熔炼结算回执");
            receiptTitle.AddToClassList("sanguo-salvage-subtitle");
            _receiptBox.Add(receiptTitle);

            _receiptHeaderLabel = new Label();
            _receiptHeaderLabel.AddToClassList("sanguo-salvage-val");
            _receiptBox.Add(_receiptHeaderLabel);

            _baseRewardsBox = CreateRewardSection("基础产出", "inventoryInstanceSalvageBaseRewards");
            _refundedMaterialsBox = CreateRewardSection("养成返还材料", "inventoryInstanceSalvageRefundedMaterials");
            _receiptBox.Add(_baseRewardsBox);
            _receiptBox.Add(_refundedMaterialsBox);

            _shell.Body.Add(_root);
            _shell.CloseRequested += OnShellCloseRequested;
            _shell.RetryRequested += OnShellRetryRequested;
            RefreshView();
        }

        public void Show(InventoryInstanceSalvageViewState state)
        {
            if (_disposed) return;
            _pending = false;
            _awaitingSalvageAck = false;
            CloseConfirmation();

            _items.Clear();
            if (state?.Items != null)
            {
                for (int i = 0; i < state.Items.Count; i++)
                {
                    var row = state.Items[i];
                    if (row != null && !string.IsNullOrWhiteSpace(row.InstanceId))
                        _items.Add(row);
                }
            }

            _hasMore = state != null && state.HasMore;
            _shell.SetPending(false, null);
            _shell.Show();
            RefreshView();
        }

        public void ShowLoading(string message)
        {
            if (_disposed) return;
            _pending = false;
            _awaitingSalvageAck = false;
            CloseConfirmation();
            UpdateInteractiveState();
            _shell.SetPending(false);
            _shell.ShowLoading(message);
        }

        public void ShowError(string message)
        {
            if (_disposed) return;
            _pending = false;
            _awaitingSalvageAck = false;
            CloseConfirmation();
            UpdateInteractiveState();
            _shell.SetPending(false);
            _shell.ShowError(message);
        }

        public void SetPending(bool pending, string message = null)
        {
            if (_disposed) return;
            _pending = pending;
            if (!pending) _awaitingSalvageAck = false;
            UpdateInteractiveState();
            _shell.SetPending(pending, message);
        }

        public void ShowReceipt(InventoryInstanceSalvageReceipt receipt)
        {
            if (_disposed) return;
            _pending = false;
            _awaitingSalvageAck = false;
            CloseConfirmation();
            _shell.SetPending(false, null);
            _shell.Show();

            if (receipt == null)
            {
                _receiptBox.style.display = DisplayStyle.None;
                UpdateInteractiveState();
                return;
            }

            var itemLabel = string.IsNullOrWhiteSpace(receipt.Name) ? (receipt.ItemId ?? string.Empty) : receipt.Name;
            _receiptHeaderLabel.text = $"实例 {receipt.InstanceId ?? string.Empty}  ·  {itemLabel}";
            PopulateRewards(_baseRewardsBox, receipt.BaseRewards, "无基础产出");
            PopulateRewards(_refundedMaterialsBox, receipt.RefundedMaterials, "无返还材料");
            _receiptBox.style.display = DisplayStyle.Flex;
            UpdateInteractiveState();
        }

        public void Hide()
        {
            if (_disposed) return;
            _pending = false;
            _awaitingSalvageAck = false;
            CloseConfirmation();
            _shell.Hide();
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;
            _shell.CloseRequested -= OnShellCloseRequested;
            _shell.RetryRequested -= OnShellRetryRequested;
            _listView.selectionChanged -= OnSelectionChanged;
            _listView.makeItem = null;
            _listView.bindItem = null;
            _listView.unbindItem = null;
            _listView.itemsSource = null;
            _loadMoreButton.clicked -= OnLoadMoreClicked;
            _reviewButton.clicked -= OnReviewClicked;
            _confirmButton.clicked -= OnConfirmClicked;
            _cancelButton.clicked -= OnCancelClicked;
            SalvageRequested = null;
            LoadMoreRequested = null;
            RetryRequested = null;
            CloseRequested = null;
            _root.RemoveFromHierarchy();
            _shell.Dispose();
        }

        private VisualElement MakeRowItem()
        {
            var row = new VisualElement();
            row.AddToClassList("sanguo-salvage-row");
            var top = new VisualElement();
            top.AddToClassList("sanguo-salvage-row-top");
            var nameLabel = new Label();
            nameLabel.AddToClassList("sanguo-salvage-row-name");
            var statusLabel = new Label();
            statusLabel.AddToClassList("sanguo-salvage-row-status");
            var metaLabel = new Label();
            metaLabel.AddToClassList("sanguo-salvage-row-meta");
            top.Add(nameLabel);
            top.Add(statusLabel);
            row.Add(top);
            row.Add(metaLabel);
            row.userData = new RowElements { NameLabel = nameLabel, MetaLabel = metaLabel, StatusLabel = statusLabel };
            return row;
        }

        private void BindRowItem(VisualElement element, int index)
        {
            if (!(element.userData is RowElements holder) || index < 0 || index >= _items.Count) return;
            var item = _items[index];
            bool salvageable = IsRowSalvageable(item);
            holder.NameLabel.text = string.IsNullOrWhiteSpace(item.Name) ? item.InstanceId : item.Name;
            holder.MetaLabel.text = $"{item.SlotLabel ?? string.Empty} {item.QualityLabel ?? string.Empty}  +{item.Enhance}/精{item.Refine}".Trim();
            holder.StatusLabel.text = salvageable ? "可熔炼" : "已锁定";
            element.EnableInClassList("sanguo-salvage-row-locked", !salvageable);
        }

        private void UnbindRowItem(VisualElement element, int index)
        {
            if (!(element.userData is RowElements holder)) return;
            holder.NameLabel.text = string.Empty;
            holder.MetaLabel.text = string.Empty;
            holder.StatusLabel.text = string.Empty;
            element.RemoveFromClassList("sanguo-salvage-row-locked");
        }

        private void RefreshView()
        {
            bool hasItems = _items.Count > 0;
            _emptyListLabel.style.display = hasItems ? DisplayStyle.None : DisplayStyle.Flex;
            _listView.style.display = hasItems ? DisplayStyle.Flex : DisplayStyle.None;
            _loadMoreButton.style.display = _hasMore ? DisplayStyle.Flex : DisplayStyle.None;

            int nextIndex = FindIndexById(_selectedInstanceId);
            if (nextIndex < 0 && hasItems) nextIndex = 0;

            _suppressSelection = true;
            _listView.Rebuild();
            if (nextIndex >= 0)
            {
                _selectedInstanceId = _items[nextIndex].InstanceId;
                _listView.SetSelection(nextIndex);
            }
            else
            {
                _selectedInstanceId = null;
                _listView.ClearSelection();
            }
            _suppressSelection = false;

            RefreshDetail();
            UpdateInteractiveState();
        }

        private void OnSelectionChanged(IEnumerable<object> _)
        {
            if (_disposed || _suppressSelection) return;
            var current = GetSelectedRow();
            var nextId = current?.InstanceId;
            if (!string.Equals(_selectedInstanceId, nextId, StringComparison.Ordinal))
            {
                _selectedInstanceId = nextId;
                CloseConfirmation();
            }
            RefreshDetail();
            UpdateInteractiveState();
        }

        private void RefreshDetail()
        {
            var row = GetSelectedRow();
            if (row == null)
            {
                _detailEmptyBox.style.display = DisplayStyle.Flex;
                _detailContent.style.display = DisplayStyle.None;
                CloseConfirmation();
                return;
            }

            _detailEmptyBox.style.display = DisplayStyle.None;
            _detailContent.style.display = DisplayStyle.Flex;
            _detailNameLabel.text = string.IsNullOrWhiteSpace(row.Name) ? row.InstanceId : row.Name;
            _instanceIdLabel.text = row.InstanceId;
            _itemIdLabel.text = row.ItemId ?? string.Empty;
            _slotQualityLabel.text = $"{row.SlotLabel ?? string.Empty} · {row.QualityLabel ?? string.Empty}".Trim(' ', '·');
            _levelLabel.text = $"强化 +{row.Enhance}  精炼 +{row.Refine}";

            bool hasSource = !string.IsNullOrWhiteSpace(row.SourceText);
            _sourceRow.style.display = hasSource ? DisplayStyle.Flex : DisplayStyle.None;
            _sourceLabel.text = hasSource ? row.SourceText : string.Empty;

            bool hasLock = !string.IsNullOrEmpty(row.LockReason);
            if (hasLock)
            {
                _lockReasonLabel.text = row.LockReason;
                _lockReasonLabel.style.display = DisplayStyle.Flex;
            }
            else if (!row.CanSalvage)
            {
                _lockReasonLabel.text = "当前实例不可熔炼";
                _lockReasonLabel.style.display = DisplayStyle.Flex;
            }
            else
            {
                _lockReasonLabel.text = string.Empty;
                _lockReasonLabel.style.display = DisplayStyle.None;
            }

            if (!IsRowSalvageable(row) || !string.Equals(_confirmInstanceId, row.InstanceId, StringComparison.Ordinal))
                CloseConfirmation();
        }

        private void UpdateInteractiveState()
        {
            bool busy = _pending || _awaitingSalvageAck;
            var row = GetSelectedRow();
            bool salvageable = IsRowSalvageable(row);
            bool confirmMatches = !string.IsNullOrEmpty(_confirmInstanceId)
                && row != null
                && salvageable
                && string.Equals(row.InstanceId, _confirmInstanceId, StringComparison.Ordinal);

            _listView.SetEnabled(!busy);
            _loadMoreButton.SetEnabled(!busy && _hasMore);
            _reviewButton.SetEnabled(!busy && salvageable && !confirmMatches);
            _confirmButton.SetEnabled(!busy && confirmMatches);
            _cancelButton.SetEnabled(!busy && confirmMatches);
        }

        private void OnReviewClicked()
        {
            if (_disposed || _pending || _awaitingSalvageAck) return;
            var row = GetSelectedRow();
            if (!IsRowSalvageable(row)) return;
            _confirmInstanceId = row.InstanceId;
            _confirmTextLabel.text = $"即将熔炼实例 {row.InstanceId}（1 件）。操作不可逆，产出以服务端结算为准。";
            _confirmBox.style.display = DisplayStyle.Flex;
            UpdateInteractiveState();
        }

        private void OnConfirmClicked()
        {
            if (_disposed || _pending || _awaitingSalvageAck) return;
            var row = GetSelectedRow();
            if (!IsRowSalvageable(row) || string.IsNullOrEmpty(_confirmInstanceId)) return;
            if (!string.Equals(row.InstanceId, _confirmInstanceId, StringComparison.Ordinal))
            {
                CloseConfirmation();
                UpdateInteractiveState();
                return;
            }

            var handler = SalvageRequested;
            if (handler == null) return;

            string targetId = _confirmInstanceId;
            _awaitingSalvageAck = true;
            CloseConfirmation();
            UpdateInteractiveState();
            _shell.SetPending(true, "正在熔炼装备实例…");
            handler.Invoke(targetId);
        }

        private void OnCancelClicked()
        {
            if (_disposed || _pending || _awaitingSalvageAck) return;
            CloseConfirmation();
            UpdateInteractiveState();
        }

        private void OnLoadMoreClicked()
        {
            if (_disposed || _pending || _awaitingSalvageAck || !_hasMore) return;
            LoadMoreRequested?.Invoke();
        }

        private void OnShellCloseRequested()
        {
            if (!_disposed) CloseRequested?.Invoke();
        }

        private void OnShellRetryRequested()
        {
            if (!_disposed) RetryRequested?.Invoke();
        }

        private void CloseConfirmation()
        {
            _confirmInstanceId = null;
            _confirmTextLabel.text = string.Empty;
            _confirmBox.style.display = DisplayStyle.None;
        }

        private InventoryInstanceSalvageRow GetSelectedRow()
        {
            int idx = _listView.selectedIndex;
            return idx >= 0 && idx < _items.Count ? _items[idx] : null;
        }

        private int FindIndexById(string instanceId)
        {
            if (string.IsNullOrEmpty(instanceId)) return -1;
            for (int i = 0; i < _items.Count; i++)
            {
                if (string.Equals(_items[i].InstanceId, instanceId, StringComparison.Ordinal)) return i;
            }
            return -1;
        }

        private static bool IsRowSalvageable(InventoryInstanceSalvageRow row)
        {
            return row != null && row.CanSalvage && string.IsNullOrEmpty(row.LockReason);
        }

        private static VisualElement CreateMetaRow(string caption, out Label valueLabel, string valueName, string valueClass)
        {
            var line = new VisualElement();
            line.AddToClassList("sanguo-salvage-meta-row");
            var key = new Label(caption);
            key.AddToClassList("sanguo-salvage-key");
            valueLabel = new Label { name = valueName };
            valueLabel.AddToClassList(valueClass);
            line.Add(key);
            line.Add(valueLabel);
            return line;
        }

        private static VisualElement CreateRewardSection(string heading, string containerName)
        {
            var section = new VisualElement { name = containerName };
            section.AddToClassList("sanguo-salvage-reward-group");
            var title = new Label(heading);
            title.AddToClassList("sanguo-salvage-reward-heading");
            section.Add(title);
            return section;
        }

        private static void PopulateRewards(VisualElement group, IReadOnlyList<PlayerHubReward> rewards, string emptyText)
        {
            while (group.childCount > 1) group.RemoveAt(group.childCount - 1);
            if (rewards == null || rewards.Count == 0)
            {
                var empty = new Label(emptyText);
                empty.AddToClassList("sanguo-salvage-muted");
                group.Add(empty);
                return;
            }

            for (int i = 0; i < rewards.Count; i++)
            {
                var reward = rewards[i];
                var entry = new Label($"{reward.Name} x{reward.Quantity}");
                entry.AddToClassList("sanguo-salvage-reward-item");
                group.Add(entry);
            }
        }
    }
}
