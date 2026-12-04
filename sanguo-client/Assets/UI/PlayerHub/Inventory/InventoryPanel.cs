using System;
using System.Collections.Generic;
using Sanguo.UI.PlayerHub;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Inventory
{
    public enum InventoryTab
    {
        Wallet,
        Items,
        Overflow
    }

    public readonly struct InventoryOpenIntent
    {
        public string ItemId { get; }
        public long Quantity { get; }
        public string Choice { get; }

        public InventoryOpenIntent(string itemId, long quantity, string choice)
        {
            ItemId = itemId;
            Quantity = quantity;
            Choice = choice;
        }
    }

    public readonly struct InventoryExchangeIntent
    {
        public string From { get; }
        public string To { get; }
        public long Quantity { get; }

        public InventoryExchangeIntent(string from, string to, long quantity)
        {
            From = from;
            To = to;
            Quantity = quantity;
        }
    }

    public class InventoryViewState
    {
        public IReadOnlyList<InventoryItemView> Wallet { get; set; }
        public IReadOnlyList<InventoryItemView> Items { get; set; }
        public IReadOnlyList<InventoryParcelView> Overflow { get; set; }
        public IReadOnlyList<InventoryExchangeView> Exchanges { get; set; }
        public bool HasMoreOverflow { get; set; }
    }

    public class InventoryItemView
    {
        public string ItemId { get; set; }
        public string Name { get; set; }
        public string Category { get; set; }
        public string Description { get; set; }
        public long Quantity { get; set; }
        public long MaxOpenQuantity { get; set; }
        public bool CanOpen { get; set; }
        public IReadOnlyList<InventoryChoiceView> Choices { get; set; }
        public bool CanSalvage { get; set; }
        public IReadOnlyList<PlayerHubReward> SalvagePerItem { get; set; }
    }

    public class InventoryChoiceView
    {
        public string Id { get; set; }
        public string Name { get; set; }
    }

    public class InventoryParcelView
    {
        public string ParcelId { get; set; }
        public string Name { get; set; }
        public string Expiry { get; set; }
        public long Quantity { get; set; }
        public bool CanClaim { get; set; }
    }

    public class InventoryExchangeView
    {
        public string From { get; set; }
        public string To { get; set; }
        public string Name { get; set; }
        public string CostText { get; set; }
        public long MaxQuantity { get; set; }
        public bool CanExchange { get; set; }
    }

    public sealed class InventoryPanel : IDisposable
    {
        private const string StyleSheetResourcePath = "SanguoInventoryPanel";
        private const string HiddenClass = "player-hub-hidden";
        private const string TabActiveClass = "player-hub-tab--active";
        private const string ErrorStatusClass = "player-hub-status--error";
        private const string FilterAllKey = "";
        private const string FilterWalletAssetKey = "__wallet_asset__";
        private const string FilterWalletExchangeKey = "__wallet_exchange__";

        private enum EntryKind
        {
            WalletItem,
            Exchange,
            InventoryItem,
            OverflowParcel
        }

        private sealed class ListEntry
        {
            public EntryKind Kind;
            public string Key;
            public string Title;
            public string Subtitle;
            public string Badge;
            public string QuantityText;
            public string FilterCategory;
            public string SearchBlob;
            public InventoryItemView Item;
            public InventoryExchangeView Exchange;
            public InventoryParcelView Parcel;
        }

        private sealed class EntryDraft
        {
            public long Quantity;
            public string ChoiceId;
        }

        private sealed class RowBinder
        {
            public VisualElement Icon;
            public string LastIconClass;
            public Label Title;
            public Label Subtitle;
            public Label Badge;
            public Label Quantity;
        }

        private readonly PlayerHubShell _shell;
        private readonly Dictionary<InventoryTab, string> _selectedKeyByTab = new Dictionary<InventoryTab, string>();
        private readonly Dictionary<InventoryTab, int> _selectedIndexByTab = new Dictionary<InventoryTab, int>();
        private readonly Dictionary<InventoryTab, string> _searchByTab = new Dictionary<InventoryTab, string>();
        private readonly Dictionary<InventoryTab, string> _categoryByTab = new Dictionary<InventoryTab, string>();
        private readonly Dictionary<InventoryTab, float> _scrollByTab = new Dictionary<InventoryTab, float>();
        private readonly Dictionary<string, EntryDraft> _drafts = new Dictionary<string, EntryDraft>(StringComparer.Ordinal);
        private readonly List<ListEntry> _allEntries = new List<ListEntry>();
        private readonly List<ListEntry> _filteredEntries = new List<ListEntry>();
        private readonly List<Button> _choiceButtons = new List<Button>();

        private readonly Button _walletTabBtn;
        private readonly Button _itemsTabBtn;
        private readonly Button _overflowTabBtn;
        private readonly Button _instanceSalvageOpenBtn;
        private readonly TextField _searchField;
        private readonly Button _clearFilterBtn;
        private readonly VisualElement _categoryBar;
        private readonly Label _listEmptyLabel;
        private readonly ListView _listView;
        private readonly Button _loadMoreBtn;

        private readonly Label _detailEmptyLabel;
        private readonly VisualElement _detailContent;
        private readonly VisualElement _detailIconElem;
        private string _lastDetailIconClass;
        private readonly Label _detailTitleLabel;
        private readonly Label _detailBadgeLabel;
        private readonly Label _detailMetaLabel;
        private readonly Label _detailDescLabel;
        private readonly VisualElement _choiceSection;
        private readonly VisualElement _choiceList;
        private readonly VisualElement _quantitySection;
        private readonly Label _quantityHeaderLabel;
        private readonly LongField _quantityField;
        private readonly Button _decBtn;
        private readonly Button _incBtn;
        private readonly Button _maxBtn;
        private readonly Label _validationLabel;
        private readonly Label _intentSummaryLabel;
        private readonly Button _primaryActionBtn;
        private readonly InventorySalvagePane _salvagePane;

        private ScrollView _listScrollView;
        private InventoryViewState _state;
        private InventoryTab _activeTab = InventoryTab.Wallet;
        private ListEntry _selectedEntry;
        private bool _suppressSelectionEvent;
        private bool _suppressSearchEvent;
        private bool _suppressQuantityEvent;
        private int _scrollRestoreVersion;
        private bool _disposed;

        public event Action CloseRequested
        {
            add
            {
                if (!_disposed)
                {
                    _shell.CloseRequested += value;
                }
            }
            remove
            {
                _shell.CloseRequested -= value;
            }
        }

        public event Action RetryRequested
        {
            add
            {
                if (!_disposed)
                {
                    _shell.RetryRequested += value;
                }
            }
            remove
            {
                _shell.RetryRequested -= value;
            }
        }

        public event Action<InventoryOpenIntent> OpenRequested;
        public event Action<InventoryExchangeIntent> ExchangeRequested;
        public event Action<InventorySalvageIntent> SalvageRequested;
        public event Action<string> ClaimOverflowRequested;
        public event Action LoadMoreOverflowRequested;
        public event Action InstanceSalvageOpenRequested;

        public static InventoryPanel TryMount(VisualElement host)
        {
            PlayerHubShell shell = PlayerHubShell.TryMount(host, "府库行囊");
            if (shell == null)
            {
                return null;
            }

            return new InventoryPanel(shell);
        }

        private InventoryPanel(PlayerHubShell shell)
        {
            _shell = shell;

            VisualElement root = new VisualElement();
            root.AddToClassList("inv-root");
            StyleSheet invStyle = Sanguo.App.HotUpdate.HotUpdateAssetProvider.LoadStyleSheet(StyleSheetResourcePath);
            if (invStyle != null) root.styleSheets.Add(invStyle);
            root.style.flexGrow = 1f;
            root.style.minHeight = 0f;
            root.style.flexDirection = FlexDirection.Column;

            VisualElement tabsBar = new VisualElement();
            tabsBar.AddToClassList("player-hub-tabs");
            tabsBar.AddToClassList("inv-tabs-bar");
            _walletTabBtn = CreateTabButton("财帛", InventoryTab.Wallet);
            _itemsTabBtn = CreateTabButton("行囊", InventoryTab.Items);
            _overflowTabBtn = CreateTabButton("暂存", InventoryTab.Overflow);
            _instanceSalvageOpenBtn = new Button
            {
                name = "inventoryInstanceSalvageOpen",
                text = "实例熔炼",
            };
            _instanceSalvageOpenBtn.AddToClassList("player-hub-button");
            _instanceSalvageOpenBtn.AddToClassList("inv-salvage-btn");
            _instanceSalvageOpenBtn.clicked += OnInstanceSalvageOpenClicked;
            tabsBar.Add(_walletTabBtn);
            tabsBar.Add(_itemsTabBtn);
            tabsBar.Add(_overflowTabBtn);
            tabsBar.Add(_instanceSalvageOpenBtn);
            root.Add(tabsBar);

            VisualElement split = new VisualElement();
            split.AddToClassList("player-hub-split");
            split.style.flexGrow = 1f;
            split.style.minHeight = 0f;

            VisualElement listPane = new VisualElement();
            listPane.AddToClassList("player-hub-list");
            listPane.AddToClassList("inv-list-pane");
            listPane.style.minHeight = 0f;
            listPane.style.flexDirection = FlexDirection.Column;

            VisualElement filterRow = new VisualElement();
            filterRow.style.flexDirection = FlexDirection.Row;
            filterRow.style.alignItems = Align.Center;
            filterRow.style.marginBottom = 6f;

            Label filterCaption = new Label("筛选");
            filterCaption.AddToClassList("player-hub-caption");
            filterCaption.style.marginRight = 6f;

            _searchField = new TextField();
            _searchField.style.flexGrow = 1f;
            _searchField.style.marginRight = 6f;
            _searchField.RegisterValueChangedCallback(OnSearchChanged);

            _clearFilterBtn = new Button(OnClearFilterClicked);
            _clearFilterBtn.text = "清除";
            _clearFilterBtn.AddToClassList("player-hub-button");

            filterRow.Add(filterCaption);
            filterRow.Add(_searchField);
            filterRow.Add(_clearFilterBtn);
            listPane.Add(filterRow);

            _categoryBar = new VisualElement();
            _categoryBar.AddToClassList("player-hub-tabs");
            _categoryBar.style.flexWrap = Wrap.Wrap;
            _categoryBar.style.marginBottom = 6f;
            listPane.Add(_categoryBar);

            _listEmptyLabel = new Label();
            _listEmptyLabel.AddToClassList("player-hub-empty");
            listPane.Add(_listEmptyLabel);

            _listView = new ListView();
            _listView.style.flexGrow = 1f;
            _listView.style.minHeight = 0f;
            _listView.virtualizationMethod = CollectionVirtualizationMethod.FixedHeight;
            _listView.fixedItemHeight = 68f;
            _listView.selectionType = SelectionType.Single;
            _listView.makeItem = MakeListRow;
            _listView.bindItem = BindListRow;
            _listView.selectionChanged += OnListSelectionChanged;
            var listSv = _listView.Q<ScrollView>();
            if (listSv != null)
            {
                listSv.verticalScrollerVisibility = ScrollerVisibility.Hidden;
                listSv.horizontalScrollerVisibility = ScrollerVisibility.Hidden;
            }
            listPane.Add(_listView);

            _loadMoreBtn = new Button(OnLoadMoreClicked);
            _loadMoreBtn.text = "加载更多暂存";
            _loadMoreBtn.AddToClassList("player-hub-button");
            _loadMoreBtn.style.marginTop = 6f;
            SetVisible(_loadMoreBtn, false);
            listPane.Add(_loadMoreBtn);

            VisualElement detailPane = new VisualElement();
            detailPane.AddToClassList("player-hub-detail");
            detailPane.AddToClassList("inv-detail-pane");
            detailPane.style.minHeight = 0f;
            detailPane.style.flexDirection = FlexDirection.Column;

            ScrollView detailScroll = new ScrollView(ScrollViewMode.Vertical)
            {
                verticalScrollerVisibility = ScrollerVisibility.Hidden,
                horizontalScrollerVisibility = ScrollerVisibility.Hidden
            };
            detailScroll.style.flexGrow = 1f;
            detailScroll.style.minHeight = 0f;

            _detailEmptyLabel = new Label("请从左侧选择一项查看详情");
            _detailEmptyLabel.AddToClassList("player-hub-empty");
            detailScroll.Add(_detailEmptyLabel);

            _detailContent = new VisualElement();
            _detailContent.style.flexDirection = FlexDirection.Column;

            VisualElement heroRow = new VisualElement();
            heroRow.AddToClassList("inv-detail-hero-row");

            VisualElement detailIconFrame = new VisualElement();
            detailIconFrame.AddToClassList("inv-detail-icon-frame");
            _detailIconElem = new VisualElement { pickingMode = PickingMode.Ignore };
            _detailIconElem.AddToClassList("inv-detail-icon");
            _detailIconElem.AddToClassList("inv-ic-default");
            _lastDetailIconClass = "inv-ic-default";
            detailIconFrame.Add(_detailIconElem);
            heroRow.Add(detailIconFrame);

            VisualElement titleRow = new VisualElement();
            titleRow.style.flexDirection = FlexDirection.Row;
            titleRow.style.flexGrow = 1f;
            titleRow.style.justifyContent = Justify.SpaceBetween;
            titleRow.style.alignItems = Align.Center;

            _detailTitleLabel = new Label();
            _detailTitleLabel.AddToClassList("player-hub-heading");
            _detailTitleLabel.style.whiteSpace = WhiteSpace.Normal;
            _detailTitleLabel.style.flexShrink = 1f;

            _detailBadgeLabel = new Label();
            _detailBadgeLabel.AddToClassList("player-hub-badge");
            _detailBadgeLabel.style.marginLeft = 8f;

            titleRow.Add(_detailTitleLabel);
            titleRow.Add(_detailBadgeLabel);
            heroRow.Add(titleRow);
            _detailContent.Add(heroRow);

            _detailMetaLabel = new Label();
            _detailMetaLabel.AddToClassList("player-hub-caption");
            _detailMetaLabel.style.whiteSpace = WhiteSpace.Normal;
            _detailMetaLabel.style.marginBottom = 6f;
            _detailContent.Add(_detailMetaLabel);

            _detailDescLabel = new Label();
            _detailDescLabel.AddToClassList("player-hub-caption");
            _detailDescLabel.style.whiteSpace = WhiteSpace.Normal;
            _detailDescLabel.style.marginBottom = 10f;
            _detailContent.Add(_detailDescLabel);

            _choiceSection = new VisualElement();
            _choiceSection.style.marginBottom = 10f;
            Label choiceHeading = new Label("指定自选（必选其一）");
            choiceHeading.AddToClassList("player-hub-caption");
            choiceHeading.style.marginBottom = 4f;
            _choiceList = new VisualElement();
            _choiceList.style.flexDirection = FlexDirection.Row;
            _choiceList.style.flexWrap = Wrap.Wrap;
            _choiceSection.Add(choiceHeading);
            _choiceSection.Add(_choiceList);
            _detailContent.Add(_choiceSection);

            _quantitySection = new VisualElement();
            _quantitySection.style.marginBottom = 10f;
            _quantityHeaderLabel = new Label();
            _quantityHeaderLabel.AddToClassList("player-hub-caption");
            _quantityHeaderLabel.style.marginBottom = 4f;

            VisualElement qtyRow = new VisualElement();
            qtyRow.style.flexDirection = FlexDirection.Row;
            qtyRow.style.alignItems = Align.Center;

            _quantityField = new LongField();
            _quantityField.style.flexGrow = 1f;
            _quantityField.style.marginRight = 6f;
            _quantityField.RegisterValueChangedCallback(OnQuantityChanged);

            _decBtn = new Button(OnDecrementClicked);
            _decBtn.text = "-1";
            _decBtn.AddToClassList("player-hub-button");
            _decBtn.style.marginRight = 4f;

            _incBtn = new Button(OnIncrementClicked);
            _incBtn.text = "+1";
            _incBtn.AddToClassList("player-hub-button");
            _incBtn.style.marginRight = 4f;

            _maxBtn = new Button(OnMaxClicked);
            _maxBtn.text = "最大";
            _maxBtn.AddToClassList("player-hub-button");

            qtyRow.Add(_quantityField);
            qtyRow.Add(_decBtn);
            qtyRow.Add(_incBtn);
            qtyRow.Add(_maxBtn);

            _validationLabel = new Label();
            _validationLabel.AddToClassList("player-hub-caption");
            _validationLabel.style.whiteSpace = WhiteSpace.Normal;
            _validationLabel.style.marginTop = 4f;

            _quantitySection.Add(_quantityHeaderLabel);
            _quantitySection.Add(qtyRow);
            _quantitySection.Add(_validationLabel);
            _detailContent.Add(_quantitySection);

            _intentSummaryLabel = new Label();
            _intentSummaryLabel.AddToClassList("player-hub-result-row");
            _intentSummaryLabel.style.whiteSpace = WhiteSpace.Normal;
            _intentSummaryLabel.style.marginBottom = 8f;
            _detailContent.Add(_intentSummaryLabel);

            VisualElement actionsBar = new VisualElement();
            actionsBar.AddToClassList("player-hub-actions");
            _primaryActionBtn = new Button(OnPrimaryActionClicked);
            _primaryActionBtn.AddToClassList("player-hub-button");
            _primaryActionBtn.AddToClassList("player-hub-button--primary");
            actionsBar.Add(_primaryActionBtn);
            _detailContent.Add(actionsBar);

            _salvagePane = new InventorySalvagePane();
            _salvagePane.Requested += OnSalvageRequested;
            _detailContent.Add(_salvagePane);

            detailScroll.Add(_detailContent);
            detailPane.Add(detailScroll);

            split.Add(listPane);
            split.Add(detailPane);
            root.Add(split);

            _shell.Body.Add(root);
            UpdateTabButtons();
            RenderEmptyDetail();
        }

        public void Show(InventoryViewState state)
        {
            if (_disposed)
            {
                return;
            }

            CaptureCurrentScroll();
            _state = state;
            PruneStaleDrafts(state);
            UpdateTabButtons();
            SyncSearchFieldForActiveTab();
            RebuildEntriesForActiveTab(true);
            _shell.Show();
        }

        public void ShowLoading(string message)
        {
            if (_disposed)
            {
                return;
            }

            _shell.ShowLoading(message);
        }

        public void ShowError(string message)
        {
            if (_disposed)
            {
                return;
            }

            _shell.ShowError(message);
        }

        public void SetPending(bool pending, string message = null)
        {
            if (_disposed)
            {
                return;
            }

            _shell.SetPending(pending, message);
            RefreshInteractiveStates();
            InventoryItemView salvageItem = _selectedEntry != null && _selectedEntry.Kind == EntryKind.InventoryItem
                ? _selectedEntry.Item
                : null;
            _salvagePane.Show(salvageItem, _shell.IsPending);
        }

        public void Hide()
        {
            if (_disposed)
            {
                return;
            }

            _shell.Hide();
        }

        public void Dispose()
        {
            if (_disposed)
            {
                return;
            }

            _disposed = true;
            _listView.selectionChanged -= OnListSelectionChanged;
            _instanceSalvageOpenBtn.clicked -= OnInstanceSalvageOpenClicked;
            _salvagePane.Requested -= OnSalvageRequested;
            _salvagePane.Dispose();
            OpenRequested = null;
            ExchangeRequested = null;
            SalvageRequested = null;
            ClaimOverflowRequested = null;
            LoadMoreOverflowRequested = null;
            InstanceSalvageOpenRequested = null;
            _allEntries.Clear();
            _filteredEntries.Clear();
            _choiceButtons.Clear();
            _drafts.Clear();
            _shell.Dispose();
        }

        private Button CreateTabButton(string label, InventoryTab tab)
        {
            Button btn = new Button(() => SwitchTab(tab));
            btn.text = label;
            btn.AddToClassList("player-hub-tab");
            return btn;
        }

        private void SwitchTab(InventoryTab tab)
        {
            if (_disposed || _shell.IsPending || _activeTab == tab)
            {
                return;
            }

            CaptureCurrentScroll();
            _activeTab = tab;
            UpdateTabButtons();
            SyncSearchFieldForActiveTab();
            RebuildEntriesForActiveTab(true);
        }

        private void UpdateTabButtons()
        {
            int walletCount = CountNonNull(_state != null ? _state.Wallet : null) +
                              CountNonNull(_state != null ? _state.Exchanges : null);
            int itemsCount = CountNonNull(_state != null ? _state.Items : null);
            int overflowCount = CountNonNull(_state != null ? _state.Overflow : null);

            _walletTabBtn.text = _state != null ? "财帛 (" + walletCount + ")" : "财帛";
            _itemsTabBtn.text = _state != null ? "行囊 (" + itemsCount + ")" : "行囊";
            _overflowTabBtn.text = _state != null ? "暂存 (" + overflowCount + ")" : "暂存";

            SetClass(_walletTabBtn, TabActiveClass, _activeTab == InventoryTab.Wallet);
            SetClass(_itemsTabBtn, TabActiveClass, _activeTab == InventoryTab.Items);
            SetClass(_overflowTabBtn, TabActiveClass, _activeTab == InventoryTab.Overflow);
        }

        private void SyncSearchFieldForActiveTab()
        {
            string query = GetSearchQuery(_activeTab);
            _suppressSearchEvent = true;
            try
            {
                _searchField.SetValueWithoutNotify(query);
            }
            finally
            {
                _suppressSearchEvent = false;
            }

            _clearFilterBtn.SetEnabled(!_shell.IsPending && !string.IsNullOrEmpty(query));
        }

        private void OnSearchChanged(ChangeEvent<string> evt)
        {
            if (_disposed || _suppressSearchEvent)
            {
                return;
            }

            string value = evt.newValue ?? string.Empty;
            _searchByTab[_activeTab] = value;
            _clearFilterBtn.SetEnabled(!_shell.IsPending && !string.IsNullOrEmpty(value));
            ApplyFilterAndBindList(false);
        }

        private void OnClearFilterClicked()
        {
            if (_disposed || _shell.IsPending)
            {
                return;
            }

            _searchByTab[_activeTab] = string.Empty;
            SyncSearchFieldForActiveTab();
            ApplyFilterAndBindList(false);
        }

        private void RebuildEntriesForActiveTab(bool preserveScroll)
        {
            _allEntries.Clear();
            Dictionary<string, int> keyOccurrences = new Dictionary<string, int>(StringComparer.Ordinal);

            if (_state != null)
            {
                if (_activeTab == InventoryTab.Wallet)
                {
                    if (_state.Wallet != null)
                    {
                        for (int i = 0; i < _state.Wallet.Count; i++)
                        {
                            InventoryItemView item = _state.Wallet[i];
                            if (item == null)
                            {
                                continue;
                            }

                            string name = SafeText(item.Name, "未命名资产");
                            string category = item.Category ?? string.Empty;
                            string key = MakeUniqueKey("w:" + (item.ItemId ?? string.Empty), keyOccurrences);
                            _allEntries.Add(new ListEntry
                            {
                                Kind = EntryKind.WalletItem,
                                Key = key,
                                Title = name,
                                Subtitle = string.IsNullOrEmpty(category) ? "资产" : "资产 · " + category,
                                Badge = item.CanOpen ? "可开启" : "资产",
                                QuantityText = "×" + item.Quantity,
                                FilterCategory = FilterWalletAssetKey,
                                SearchBlob = name + " " + category + " 资产",
                                Item = item
                            });
                        }
                    }

                    if (_state.Exchanges != null)
                    {
                        for (int i = 0; i < _state.Exchanges.Count; i++)
                        {
                            InventoryExchangeView ex = _state.Exchanges[i];
                            if (ex == null)
                            {
                                continue;
                            }

                            string name = SafeText(ex.Name, "未命名兑换");
                            string cost = SafeText(ex.CostText, "未标明消耗");
                            string key = MakeUniqueKey("x:" + (ex.From ?? string.Empty) + "\u001f" + (ex.To ?? string.Empty), keyOccurrences);
                            _allEntries.Add(new ListEntry
                            {
                                Kind = EntryKind.Exchange,
                                Key = key,
                                Title = name,
                                Subtitle = cost,
                                Badge = ex.CanExchange ? "可兑换" : "不可兑换",
                                QuantityText = "上限 " + ex.MaxQuantity,
                                FilterCategory = FilterWalletExchangeKey,
                                SearchBlob = name + " " + cost + " 兑换",
                                Exchange = ex
                            });
                        }
                    }
                }
                else if (_activeTab == InventoryTab.Items)
                {
                    if (_state.Items != null)
                    {
                        for (int i = 0; i < _state.Items.Count; i++)
                        {
                            InventoryItemView item = _state.Items[i];
                            if (item == null)
                            {
                                continue;
                            }

                            string name = SafeText(item.Name, "未命名物品");
                            string category = item.Category ?? string.Empty;
                            string key = MakeUniqueKey("i:" + (item.ItemId ?? string.Empty), keyOccurrences);
                            _allEntries.Add(new ListEntry
                            {
                                Kind = EntryKind.InventoryItem,
                                Key = key,
                                Title = name,
                                Subtitle = string.IsNullOrEmpty(category) ? "常规" : category,
                                Badge = item.CanOpen ? "可开启" : "不可开启",
                                QuantityText = "×" + item.Quantity,
                                FilterCategory = category,
                                SearchBlob = name + " " + category,
                                Item = item
                            });
                        }
                    }
                }
                else if (_activeTab == InventoryTab.Overflow)
                {
                    if (_state.Overflow != null)
                    {
                        for (int i = 0; i < _state.Overflow.Count; i++)
                        {
                            InventoryParcelView parcel = _state.Overflow[i];
                            if (parcel == null)
                            {
                                continue;
                            }

                            string name = SafeText(parcel.Name, "未命名暂存");
                            string expiry = SafeText(parcel.Expiry, "未标明期限");
                            string key = MakeUniqueKey("o:" + (parcel.ParcelId ?? string.Empty), keyOccurrences);
                            _allEntries.Add(new ListEntry
                            {
                                Kind = EntryKind.OverflowParcel,
                                Key = key,
                                Title = name,
                                Subtitle = "期限：" + expiry,
                                Badge = parcel.CanClaim ? "可领取" : "不可领取",
                                QuantityText = "×" + parcel.Quantity,
                                FilterCategory = FilterAllKey,
                                SearchBlob = name + " " + expiry,
                                Parcel = parcel
                            });
                        }
                    }
                }
            }

            RebuildCategoryBar();
            ApplyFilterAndBindList(preserveScroll);
            UpdateLoadMoreButton();
        }

        private void RebuildCategoryBar()
        {
            _categoryBar.Clear();

            if (_activeTab == InventoryTab.Overflow)
            {
                _categoryByTab[_activeTab] = FilterAllKey;
                SetVisible(_categoryBar, false);
                return;
            }

            List<KeyValuePair<string, string>> categories = new List<KeyValuePair<string, string>>();
            categories.Add(new KeyValuePair<string, string>(FilterAllKey, "全部"));

            if (_activeTab == InventoryTab.Wallet)
            {
                bool hasAssets = false;
                bool hasExchanges = false;
                for (int i = 0; i < _allEntries.Count; i++)
                {
                    if (_allEntries[i].Kind == EntryKind.WalletItem)
                    {
                        hasAssets = true;
                    }
                    else if (_allEntries[i].Kind == EntryKind.Exchange)
                    {
                        hasExchanges = true;
                    }
                }

                if (hasAssets)
                {
                    categories.Add(new KeyValuePair<string, string>(FilterWalletAssetKey, "资产"));
                }

                if (hasExchanges)
                {
                    categories.Add(new KeyValuePair<string, string>(FilterWalletExchangeKey, "兑换"));
                }
            }
            else if (_activeTab == InventoryTab.Items)
            {
                HashSet<string> seen = new HashSet<string>(StringComparer.Ordinal);
                for (int i = 0; i < _allEntries.Count; i++)
                {
                    string cat = _allEntries[i].FilterCategory;
                    if (!string.IsNullOrEmpty(cat) && seen.Add(cat))
                    {
                        categories.Add(new KeyValuePair<string, string>(cat, cat));
                    }
                }
            }

            if (categories.Count <= 1)
            {
                _categoryByTab[_activeTab] = FilterAllKey;
                SetVisible(_categoryBar, false);
                return;
            }

            string activeCategory = GetSelectedCategory(_activeTab);
            bool activeStillExists = false;
            for (int i = 0; i < categories.Count; i++)
            {
                if (string.Equals(categories[i].Key, activeCategory, StringComparison.Ordinal))
                {
                    activeStillExists = true;
                    break;
                }
            }

            if (!activeStillExists)
            {
                activeCategory = FilterAllKey;
                _categoryByTab[_activeTab] = FilterAllKey;
            }

            SetVisible(_categoryBar, true);
            for (int i = 0; i < categories.Count; i++)
            {
                string catKey = categories[i].Key;
                string catLabel = categories[i].Value;
                Button btn = new Button(() => OnCategoryClicked(catKey));
                btn.text = catLabel;
                btn.AddToClassList("player-hub-tab");
                SetClass(btn, TabActiveClass, string.Equals(catKey, activeCategory, StringComparison.Ordinal));
                _categoryBar.Add(btn);
            }
        }

        private void OnCategoryClicked(string categoryKey)
        {
            if (_disposed || _shell.IsPending)
            {
                return;
            }

            if (string.Equals(GetSelectedCategory(_activeTab), categoryKey, StringComparison.Ordinal))
            {
                return;
            }

            _categoryByTab[_activeTab] = categoryKey;
            RebuildCategoryBar();
            ApplyFilterAndBindList(false);
        }

        private void ApplyFilterAndBindList(bool preserveScroll)
        {
            _filteredEntries.Clear();
            string query = GetSearchQuery(_activeTab).Trim();
            string category = GetSelectedCategory(_activeTab);

            for (int i = 0; i < _allEntries.Count; i++)
            {
                ListEntry entry = _allEntries[i];
                if (!string.IsNullOrEmpty(category) &&
                    !string.Equals(entry.FilterCategory, category, StringComparison.Ordinal))
                {
                    continue;
                }

                if (!string.IsNullOrEmpty(query) &&
                    entry.SearchBlob.IndexOf(query, StringComparison.OrdinalIgnoreCase) < 0)
                {
                    continue;
                }

                _filteredEntries.Add(entry);
            }

            bool isEmpty = _filteredEntries.Count == 0;
            SetVisible(_listEmptyLabel, isEmpty);
            SetVisible(_listView, !isEmpty);
            if (isEmpty)
            {
                _listEmptyLabel.text = BuildEmptyListMessage(!string.IsNullOrEmpty(query) || !string.IsNullOrEmpty(category));
            }

            int targetIndex = ResolveSelectionIndex();
            _selectedEntry = targetIndex >= 0 ? _filteredEntries[targetIndex] : null;
            if (_selectedEntry != null)
            {
                _selectedKeyByTab[_activeTab] = _selectedEntry.Key;
                _selectedIndexByTab[_activeTab] = targetIndex;
            }

            _suppressSelectionEvent = true;
            try
            {
                _listView.itemsSource = _filteredEntries;
                _listView.Rebuild();
                if (targetIndex >= 0)
                {
                    _listView.SetSelectionWithoutNotify(new int[] { targetIndex });
                }
                else
                {
                    _listView.ClearSelection();
                }
            }
            finally
            {
                _suppressSelectionEvent = false;
            }

            if (preserveScroll && !isEmpty)
            {
                RestoreCurrentScroll();
            }
            else if (!isEmpty)
            {
                SetScrollPosition(0f);
            }

            RenderSelectedDetail();
        }

        private int ResolveSelectionIndex()
        {
            if (_filteredEntries.Count == 0)
            {
                return -1;
            }

            string preferredKey;
            if (_selectedKeyByTab.TryGetValue(_activeTab, out preferredKey) && !string.IsNullOrEmpty(preferredKey))
            {
                for (int i = 0; i < _filteredEntries.Count; i++)
                {
                    if (string.Equals(_filteredEntries[i].Key, preferredKey, StringComparison.Ordinal))
                    {
                        return i;
                    }
                }
            }

            int lastIndex;
            if (_selectedIndexByTab.TryGetValue(_activeTab, out lastIndex) && lastIndex >= 0)
            {
                return lastIndex < _filteredEntries.Count ? lastIndex : _filteredEntries.Count - 1;
            }

            return 0;
        }

        private VisualElement MakeListRow()
        {
            VisualElement row = new VisualElement();
            row.AddToClassList("player-hub-row");
            row.AddToClassList("inv-row-card");
            row.style.flexDirection = FlexDirection.Row;
            row.style.alignItems = Align.Center;
            row.style.justifyContent = Justify.SpaceBetween;

            VisualElement iconFrame = new VisualElement { pickingMode = PickingMode.Ignore };
            iconFrame.AddToClassList("inv-item-icon-frame");
            VisualElement icon = new VisualElement { pickingMode = PickingMode.Ignore };
            icon.AddToClassList("inv-item-icon");
            iconFrame.Add(icon);

            VisualElement leftCol = new VisualElement();
            leftCol.style.flexDirection = FlexDirection.Column;
            leftCol.style.flexGrow = 1f;
            leftCol.style.flexShrink = 1f;
            leftCol.style.marginRight = 8f;

            Label title = new Label();
            title.AddToClassList("player-hub-list-title");
            Label subtitle = new Label();
            subtitle.AddToClassList("player-hub-caption");

            leftCol.Add(title);
            leftCol.Add(subtitle);

            VisualElement rightCol = new VisualElement();
            rightCol.style.flexDirection = FlexDirection.Column;
            rightCol.style.alignItems = Align.FlexEnd;
            rightCol.style.flexShrink = 0f;

            Label badge = new Label();
            badge.AddToClassList("player-hub-badge");
            Label quantity = new Label();
            quantity.AddToClassList("player-hub-caption");

            rightCol.Add(badge);
            rightCol.Add(quantity);

            row.Add(iconFrame);
            row.Add(leftCol);
            row.Add(rightCol);
            row.userData = new RowBinder
            {
                Icon = icon,
                Title = title,
                Subtitle = subtitle,
                Badge = badge,
                Quantity = quantity
            };

            return row;
        }

        private void BindListRow(VisualElement element, int index)
        {
            RowBinder binder = element.userData as RowBinder;
            if (binder == null || index < 0 || index >= _filteredEntries.Count)
            {
                return;
            }

            ListEntry entry = _filteredEntries[index];
            string iconClass = ResolveItemIconClass(entry.Title, entry.FilterCategory);
            if (!string.Equals(binder.LastIconClass, iconClass, StringComparison.Ordinal))
            {
                if (!string.IsNullOrEmpty(binder.LastIconClass)) binder.Icon.RemoveFromClassList(binder.LastIconClass);
                binder.Icon.AddToClassList(iconClass);
                binder.LastIconClass = iconClass;
            }
            binder.Title.text = entry.Title;
            binder.Subtitle.text = entry.Subtitle;
            binder.Badge.text = entry.Badge;
            binder.Quantity.text = entry.QuantityText;
        }

        private static string ResolveItemIconClass(string title, string category)
        {
            string probe = string.Concat(title ?? string.Empty, " ", category ?? string.Empty);
            if (probe.IndexOf("元宝", StringComparison.Ordinal) >= 0 || probe.IndexOf("龙璧", StringComparison.Ordinal) >= 0) return "inv-ic-ingot";
            if (probe.IndexOf("铜", StringComparison.Ordinal) >= 0) return "inv-ic-coin";
            if (probe.IndexOf("书", StringComparison.Ordinal) >= 0 || probe.IndexOf("卷", StringComparison.Ordinal) >= 0 || probe.IndexOf("简", StringComparison.Ordinal) >= 0) return "inv-ic-book";
            if (probe.IndexOf("装", StringComparison.Ordinal) >= 0 || probe.IndexOf("甲", StringComparison.Ordinal) >= 0) return "inv-ic-gear";
            if (probe.IndexOf("箱", StringComparison.Ordinal) >= 0 || probe.IndexOf("袋", StringComparison.Ordinal) >= 0) return "inv-ic-bag";
            return "inv-ic-default";
        }

        private void UpdateDetailIcon(string title, string category)
        {
            string iconClass = ResolveItemIconClass(title, category);
            if (string.Equals(_lastDetailIconClass, iconClass, StringComparison.Ordinal)) return;
            if (!string.IsNullOrEmpty(_lastDetailIconClass)) _detailIconElem.RemoveFromClassList(_lastDetailIconClass);
            _detailIconElem.AddToClassList(iconClass);
            _lastDetailIconClass = iconClass;
        }

        private void OnListSelectionChanged(IEnumerable<object> selectedItems)
        {
            if (_disposed || _suppressSelectionEvent)
            {
                return;
            }

            ListEntry chosen = null;
            if (selectedItems != null)
            {
                foreach (object obj in selectedItems)
                {
                    chosen = obj as ListEntry;
                    if (chosen != null)
                    {
                        break;
                    }
                }
            }

            _selectedEntry = chosen;
            if (chosen != null)
            {
                _selectedKeyByTab[_activeTab] = chosen.Key;
                _selectedIndexByTab[_activeTab] = _listView.selectedIndex;
            }

            RenderSelectedDetail();
        }

        private void RenderSelectedDetail()
        {
            if (_selectedEntry == null)
            {
                RenderEmptyDetail();
                return;
            }

            SetVisible(_detailEmptyLabel, false);
            SetVisible(_detailContent, true);

            if (_selectedEntry.Kind == EntryKind.WalletItem || _selectedEntry.Kind == EntryKind.InventoryItem)
            {
                RenderItemDetail(_selectedEntry, _selectedEntry.Item);
            }
            else if (_selectedEntry.Kind == EntryKind.Exchange)
            {
                RenderExchangeDetail(_selectedEntry, _selectedEntry.Exchange);
            }
            else
            {
                RenderParcelDetail(_selectedEntry.Parcel);
            }

            RefreshInteractiveStates();
            InventoryItemView salvageItem = _selectedEntry.Kind == EntryKind.InventoryItem
                ? _selectedEntry.Item
                : null;
            _salvagePane.Show(salvageItem, _shell.IsPending);
        }

        private void RenderEmptyDetail()
        {
            SetVisible(_detailEmptyLabel, true);
            SetVisible(_detailContent, false);
            _salvagePane.Show(null, _shell.IsPending);
        }

        private void OnSalvageRequested(InventorySalvageIntent intent)
        {
            if (_disposed || _shell.IsPending)
            {
                return;
            }

            if (_selectedEntry == null || _selectedEntry.Kind != EntryKind.InventoryItem || _selectedEntry.Item == null)
            {
                return;
            }

            if (string.IsNullOrEmpty(intent.ItemId) || !string.Equals(intent.ItemId, _selectedEntry.Item.ItemId, StringComparison.Ordinal))
            {
                return;
            }

            SalvageRequested?.Invoke(intent);
        }

        private void RenderItemDetail(ListEntry entry, InventoryItemView item)
        {
            _detailTitleLabel.text = SafeText(item.Name, "未命名物品");
            UpdateDetailIcon(item.Name, item.Category);
            _detailBadgeLabel.text = item.CanOpen ? "可开启" : "不可开启";

            string categoryText = string.IsNullOrEmpty(item.Category) ? "常规" : item.Category;
            string meta = "分类：" + categoryText + "　｜　持有：" + item.Quantity;
            if (item.CanOpen)
            {
                meta += "　｜　单次上限：" + item.MaxOpenQuantity;
            }
            _detailMetaLabel.text = meta;

            string desc = item.Description;
            _detailDescLabel.text = string.IsNullOrEmpty(desc) ? "暂无物品说明。" : desc;

            EntryDraft draft = GetOrCreateDraft(entry.Key);
            RebuildChoiceList(item, draft);

            bool showQuantity = item.CanOpen;
            SetVisible(_quantitySection, showQuantity);
            if (showQuantity)
            {
                _quantityHeaderLabel.text = "开启数量（须为正整数，单次最多 " + item.MaxOpenQuantity + "）";
                SetQuantityFieldSilent(draft.Quantity);
            }

            _primaryActionBtn.text = "确认开启";
            UpdateActionSummaryAndValidation();
        }

        private void RenderExchangeDetail(ListEntry entry, InventoryExchangeView exchange)
        {
            _detailTitleLabel.text = SafeText(exchange.Name, "未命名兑换");
            UpdateDetailIcon(exchange.Name, "兑换");
            _detailBadgeLabel.text = exchange.CanExchange ? "可兑换" : "不可兑换";

            string costText = SafeText(exchange.CostText, "未标明消耗");
            _detailMetaLabel.text = "消耗：" + costText + "　｜　单次上限：" + exchange.MaxQuantity;
            _detailDescLabel.text = exchange.CanExchange
                ? "确认数量后将发起兑换请求，最终结果以服务端回执为准。"
                : "当前条目不可兑换。";

            _choiceList.Clear();
            _choiceButtons.Clear();
            SetVisible(_choiceSection, false);

            EntryDraft draft = GetOrCreateDraft(entry.Key);
            SetVisible(_quantitySection, exchange.CanExchange);
            if (exchange.CanExchange)
            {
                _quantityHeaderLabel.text = "兑换数量（须为正整数，单次最多 " + exchange.MaxQuantity + "）";
                SetQuantityFieldSilent(draft.Quantity);
            }

            _primaryActionBtn.text = "确认兑换";
            UpdateActionSummaryAndValidation();
        }

        private void RenderParcelDetail(InventoryParcelView parcel)
        {
            _detailTitleLabel.text = SafeText(parcel.Name, "未命名暂存");
            UpdateDetailIcon(parcel.Name, "暂存");
            _detailBadgeLabel.text = parcel.CanClaim ? "可领取" : "不可领取";

            string expiry = SafeText(parcel.Expiry, "未标明期限");
            _detailMetaLabel.text = "数量：" + parcel.Quantity + "　｜　期限：" + expiry;
            _detailDescLabel.text = parcel.CanClaim
                ? "领取后将由服务端处理入库，请以最新快照为准。"
                : "当前暂存包裹不可领取。";

            _choiceList.Clear();
            _choiceButtons.Clear();
            SetVisible(_choiceSection, false);
            SetVisible(_quantitySection, false);

            _primaryActionBtn.text = "确认领取";
            UpdateActionSummaryAndValidation();
        }

        private void RebuildChoiceList(InventoryItemView item, EntryDraft draft)
        {
            _choiceList.Clear();
            _choiceButtons.Clear();

            bool hasChoices = item.Choices != null && item.Choices.Count > 0;
            SetVisible(_choiceSection, hasChoices);
            if (!hasChoices)
            {
                return;
            }

            for (int i = 0; i < item.Choices.Count; i++)
            {
                InventoryChoiceView choice = item.Choices[i];
                if (choice == null || string.IsNullOrEmpty(choice.Id))
                {
                    continue;
                }

                string choiceId = choice.Id;
                Button btn = new Button(() => OnChoiceSelected(choiceId));
                btn.text = SafeText(choice.Name, "未命名选项");
                btn.userData = choiceId;
                btn.AddToClassList("player-hub-tab");
                btn.style.marginRight = 6f;
                btn.style.marginBottom = 4f;
                SetClass(btn, TabActiveClass, string.Equals(draft.ChoiceId, choiceId, StringComparison.Ordinal));
                _choiceList.Add(btn);
                _choiceButtons.Add(btn);
            }
        }

        private void OnChoiceSelected(string choiceId)
        {
            if (_disposed || _shell.IsPending || _selectedEntry == null || _selectedEntry.Item == null)
            {
                return;
            }

            EntryDraft draft = GetOrCreateDraft(_selectedEntry.Key);
            draft.ChoiceId = choiceId;
            for (int i = 0; i < _choiceButtons.Count; i++)
            {
                string btnId = _choiceButtons[i].userData as string;
                SetClass(_choiceButtons[i], TabActiveClass, string.Equals(btnId, choiceId, StringComparison.Ordinal));
            }

            UpdateActionSummaryAndValidation();
            RefreshInteractiveStates();
        }

        private void OnQuantityChanged(ChangeEvent<long> evt)
        {
            if (_disposed || _suppressQuantityEvent || _selectedEntry == null)
            {
                return;
            }

            EntryDraft draft = GetOrCreateDraft(_selectedEntry.Key);
            draft.Quantity = evt.newValue;
            UpdateActionSummaryAndValidation();
            RefreshInteractiveStates();
        }

        private void OnDecrementClicked()
        {
            long max = GetActiveMaxQuantity();
            if (_disposed || _shell.IsPending || _selectedEntry == null || max < 1L)
            {
                return;
            }

            EntryDraft draft = GetOrCreateDraft(_selectedEntry.Key);
            long next = draft.Quantity <= 1L ? 1L : (draft.Quantity > max ? max : draft.Quantity - 1L);
            ApplyDraftQuantity(draft, next);
        }

        private void OnIncrementClicked()
        {
            long max = GetActiveMaxQuantity();
            if (_disposed || _shell.IsPending || _selectedEntry == null || max < 1L)
            {
                return;
            }

            EntryDraft draft = GetOrCreateDraft(_selectedEntry.Key);
            long next = draft.Quantity < 1L ? 1L : (draft.Quantity >= max ? max : draft.Quantity + 1L);
            ApplyDraftQuantity(draft, next);
        }

        private void OnMaxClicked()
        {
            long max = GetActiveMaxQuantity();
            if (_disposed || _shell.IsPending || _selectedEntry == null || max < 1L)
            {
                return;
            }

            EntryDraft draft = GetOrCreateDraft(_selectedEntry.Key);
            ApplyDraftQuantity(draft, max);
        }

        private void ApplyDraftQuantity(EntryDraft draft, long quantity)
        {
            draft.Quantity = quantity;
            SetQuantityFieldSilent(quantity);
            UpdateActionSummaryAndValidation();
            RefreshInteractiveStates();
        }

        private void SetQuantityFieldSilent(long value)
        {
            _suppressQuantityEvent = true;
            try
            {
                _quantityField.SetValueWithoutNotify(value);
            }
            finally
            {
                _suppressQuantityEvent = false;
            }
        }

        private void UpdateActionSummaryAndValidation()
        {
            if (_selectedEntry == null)
            {
                return;
            }

            string errorMessage;
            string summary;
            bool canSubmit = EvaluateSelectedAction(out errorMessage, out summary);

            bool hasError = !string.IsNullOrEmpty(errorMessage);
            SetVisible(_validationLabel, hasError);
            _validationLabel.text = hasError ? errorMessage : string.Empty;
            SetClass(_validationLabel, ErrorStatusClass, hasError);

            _intentSummaryLabel.text = summary;
            _primaryActionBtn.SetEnabled(!_shell.IsPending && canSubmit);
        }

        private bool EvaluateSelectedAction(out string errorMessage, out string summary)
        {
            errorMessage = null;
            summary = string.Empty;

            if (_selectedEntry == null)
            {
                return false;
            }

            if (_selectedEntry.Kind == EntryKind.WalletItem || _selectedEntry.Kind == EntryKind.InventoryItem)
            {
                InventoryItemView item = _selectedEntry.Item;
                string itemName = SafeText(item.Name, "未命名物品");
                if (!item.CanOpen)
                {
                    summary = "当前物品不可开启。";
                    return false;
                }

                if (string.IsNullOrEmpty(item.ItemId))
                {
                    errorMessage = "物品标识缺失，无法发起开启。";
                    summary = "当前条目无法执行开启。";
                    return false;
                }

                EntryDraft draft = GetOrCreateDraft(_selectedEntry.Key);
                if (!ValidateQuantity(draft.Quantity, item.MaxOpenQuantity, out errorMessage))
                {
                    summary = "请调整合法开启数量后再确认。";
                    return false;
                }

                bool requiresChoice = item.Choices != null && item.Choices.Count > 0;
                if (requiresChoice)
                {
                    InventoryChoiceView matchedChoice = FindValidChoice(item.Choices, draft.ChoiceId);
                    if (matchedChoice == null)
                    {
                        bool anyValidChoice = HasAnyValidChoice(item.Choices);
                        errorMessage = anyValidChoice
                            ? (string.IsNullOrEmpty(draft.ChoiceId) ? "请先明确选择一项指定物品。" : "原选项已失效，请重新选择。")
                            : "可选条目无效，当前无法开启。";
                        summary = "待执行：请先选择指定自选物品。";
                        return false;
                    }

                    summary = "待执行：开启「" + itemName + "」× " + draft.Quantity +
                              "，指定自选「" + SafeText(matchedChoice.Name, "未命名选项") + "」";
                    return true;
                }

                summary = "待执行：开启「" + itemName + "」× " + draft.Quantity;
                return true;
            }

            if (_selectedEntry.Kind == EntryKind.Exchange)
            {
                InventoryExchangeView ex = _selectedEntry.Exchange;
                string exName = SafeText(ex.Name, "未命名兑换");
                if (!ex.CanExchange)
                {
                    summary = "当前条目不可兑换。";
                    return false;
                }

                if (string.IsNullOrEmpty(ex.From) || string.IsNullOrEmpty(ex.To))
                {
                    errorMessage = "兑换标识缺失，无法发起兑换。";
                    summary = "当前条目无法执行兑换。";
                    return false;
                }

                EntryDraft draft = GetOrCreateDraft(_selectedEntry.Key);
                if (!ValidateQuantity(draft.Quantity, ex.MaxQuantity, out errorMessage))
                {
                    summary = "请调整合法兑换数量后再确认。";
                    return false;
                }

                string costSuffix = string.IsNullOrEmpty(ex.CostText) ? string.Empty : "（" + ex.CostText + "）";
                summary = "待执行：兑换「" + exName + "」× " + draft.Quantity + costSuffix;
                return true;
            }

            InventoryParcelView parcel = _selectedEntry.Parcel;
            string parcelName = SafeText(parcel.Name, "未命名暂存");
            if (!parcel.CanClaim)
            {
                summary = "当前暂存包裹不可领取。";
                return false;
            }

            if (string.IsNullOrEmpty(parcel.ParcelId))
            {
                summary = "包裹标识缺失，无法领取。";
                return false;
            }

            summary = "待执行：领取暂存「" + parcelName + "」× " + parcel.Quantity;
            return true;
        }

        private void OnPrimaryActionClicked()
        {
            if (_disposed || _shell.IsPending || _state == null || _selectedEntry == null)
            {
                return;
            }

            string errorMessage;
            string summary;
            if (!EvaluateSelectedAction(out errorMessage, out summary))
            {
                UpdateActionSummaryAndValidation();
                return;
            }

            if (_selectedEntry.Kind == EntryKind.WalletItem || _selectedEntry.Kind == EntryKind.InventoryItem)
            {
                InventoryItemView item = _selectedEntry.Item;
                EntryDraft draft = GetOrCreateDraft(_selectedEntry.Key);
                string resolvedChoice = null;
                if (item.Choices != null && item.Choices.Count > 0)
                {
                    InventoryChoiceView matched = FindValidChoice(item.Choices, draft.ChoiceId);
                    if (matched == null)
                    {
                        UpdateActionSummaryAndValidation();
                        return;
                    }

                    resolvedChoice = matched.Id;
                }

                Action<InventoryOpenIntent> handler = OpenRequested;
                if (handler != null)
                {
                    handler(new InventoryOpenIntent(item.ItemId, draft.Quantity, resolvedChoice));
                }
                return;
            }

            if (_selectedEntry.Kind == EntryKind.Exchange)
            {
                InventoryExchangeView ex = _selectedEntry.Exchange;
                EntryDraft draft = GetOrCreateDraft(_selectedEntry.Key);
                Action<InventoryExchangeIntent> handler = ExchangeRequested;
                if (handler != null)
                {
                    handler(new InventoryExchangeIntent(ex.From, ex.To, draft.Quantity));
                }
                return;
            }

            InventoryParcelView parcel = _selectedEntry.Parcel;
            Action<string> claimHandler = ClaimOverflowRequested;
            if (claimHandler != null)
            {
                claimHandler(parcel.ParcelId);
            }
        }

        private void OnLoadMoreClicked()
        {
            if (_disposed || _shell.IsPending || _state == null || !_state.HasMoreOverflow || _activeTab != InventoryTab.Overflow)
            {
                return;
            }

            Action handler = LoadMoreOverflowRequested;
            if (handler != null)
            {
                handler();
            }
        }

        private void UpdateLoadMoreButton()
        {
            bool show = _activeTab == InventoryTab.Overflow && _state != null && _state.HasMoreOverflow;
            SetVisible(_loadMoreBtn, show);
            _loadMoreBtn.SetEnabled(show && !_shell.IsPending);
        }

        private void RefreshInteractiveStates()
        {
            bool enabled = !_shell.IsPending;
            _walletTabBtn.SetEnabled(enabled);
            _itemsTabBtn.SetEnabled(enabled);
            _overflowTabBtn.SetEnabled(enabled);
            _instanceSalvageOpenBtn.SetEnabled(enabled);
            _searchField.SetEnabled(enabled);
            _clearFilterBtn.SetEnabled(enabled && !string.IsNullOrEmpty(GetSearchQuery(_activeTab)));
            _loadMoreBtn.SetEnabled(enabled && _activeTab == InventoryTab.Overflow && _state != null && _state.HasMoreOverflow);

            long max = GetActiveMaxQuantity();
            bool hasQuantityAction = enabled && max >= 1L && IsActiveQuantityEditable();
            _quantityField.SetEnabled(hasQuantityAction);
            _decBtn.SetEnabled(hasQuantityAction);
            _incBtn.SetEnabled(hasQuantityAction);
            _maxBtn.SetEnabled(hasQuantityAction);

            for (int i = 0; i < _choiceButtons.Count; i++)
            {
                _choiceButtons[i].SetEnabled(enabled && _selectedEntry != null && _selectedEntry.Item != null && _selectedEntry.Item.CanOpen);
            }

            if (_selectedEntry != null)
            {
                UpdateActionSummaryAndValidation();
            }
            else
            {
                _primaryActionBtn.SetEnabled(false);
            }
        }

        private void OnInstanceSalvageOpenClicked()
        {
            if (_disposed || _shell.IsPending)
            {
                return;
            }

            InstanceSalvageOpenRequested?.Invoke();
        }

        private bool IsActiveQuantityEditable()
        {
            if (_selectedEntry == null)
            {
                return false;
            }

            if (_selectedEntry.Kind == EntryKind.WalletItem || _selectedEntry.Kind == EntryKind.InventoryItem)
            {
                return _selectedEntry.Item != null && _selectedEntry.Item.CanOpen;
            }

            if (_selectedEntry.Kind == EntryKind.Exchange)
            {
                return _selectedEntry.Exchange != null && _selectedEntry.Exchange.CanExchange;
            }

            return false;
        }

        private long GetActiveMaxQuantity()
        {
            if (_selectedEntry == null)
            {
                return 0L;
            }

            if (_selectedEntry.Kind == EntryKind.WalletItem || _selectedEntry.Kind == EntryKind.InventoryItem)
            {
                return _selectedEntry.Item != null ? _selectedEntry.Item.MaxOpenQuantity : 0L;
            }

            if (_selectedEntry.Kind == EntryKind.Exchange)
            {
                return _selectedEntry.Exchange != null ? _selectedEntry.Exchange.MaxQuantity : 0L;
            }

            return 0L;
        }

        private void CaptureCurrentScroll()
        {
            ScrollView sv = GetListScrollView();
            if (sv != null && sv.verticalScroller != null)
            {
                _scrollByTab[_activeTab] = sv.verticalScroller.value;
            }
        }

        private void RestoreCurrentScroll()
        {
            float saved;
            if (!_scrollByTab.TryGetValue(_activeTab, out saved))
            {
                saved = 0f;
            }

            SetScrollPosition(saved);
        }

        private void SetScrollPosition(float targetY)
        {
            int version = ++_scrollRestoreVersion;
            ApplyScrollValue(targetY);
            _listView.schedule.Execute(() =>
            {
                if (_disposed || version != _scrollRestoreVersion)
                {
                    return;
                }

                ApplyScrollValue(targetY);
            });
        }

        private void ApplyScrollValue(float targetY)
        {
            ScrollView sv = GetListScrollView();
            if (sv == null || sv.verticalScroller == null)
            {
                return;
            }

            float clamped = targetY < 0f ? 0f : targetY;
            float high = sv.verticalScroller.highValue;
            if (high >= 0f && clamped > high)
            {
                clamped = high;
            }

            sv.verticalScroller.value = clamped;
        }

        private ScrollView GetListScrollView()
        {
            if (_listScrollView == null)
            {
                _listScrollView = _listView.Q<ScrollView>();
            }

            return _listScrollView;
        }

        private EntryDraft GetOrCreateDraft(string key)
        {
            EntryDraft draft;
            if (!_drafts.TryGetValue(key, out draft))
            {
                draft = new EntryDraft
                {
                    Quantity = 1L,
                    ChoiceId = null
                };
                _drafts[key] = draft;
            }

            return draft;
        }

        private void PruneStaleDrafts(InventoryViewState state)
        {
            if (_drafts.Count == 0)
            {
                return;
            }

            if (state == null)
            {
                _drafts.Clear();
                return;
            }

            HashSet<string> validKeys = new HashSet<string>(StringComparer.Ordinal);
            Dictionary<string, int> occurrences = new Dictionary<string, int>(StringComparer.Ordinal);
            CollectItemKeys("w:", state.Wallet, validKeys, occurrences);
            CollectExchangeKeys(state.Exchanges, validKeys, occurrences);
            occurrences.Clear();
            CollectItemKeys("i:", state.Items, validKeys, occurrences);

            List<string> stale = null;
            foreach (KeyValuePair<string, EntryDraft> pair in _drafts)
            {
                if (!validKeys.Contains(pair.Key))
                {
                    if (stale == null)
                    {
                        stale = new List<string>();
                    }
                    stale.Add(pair.Key);
                }
            }

            if (stale != null)
            {
                for (int i = 0; i < stale.Count; i++)
                {
                    _drafts.Remove(stale[i]);
                }
            }
        }

        private static void CollectItemKeys(string prefix, IReadOnlyList<InventoryItemView> list, HashSet<string> target, Dictionary<string, int> occurrences)
        {
            if (list == null)
            {
                return;
            }

            for (int i = 0; i < list.Count; i++)
            {
                InventoryItemView item = list[i];
                if (item != null)
                {
                    target.Add(MakeUniqueKey(prefix + (item.ItemId ?? string.Empty), occurrences));
                }
            }
        }

        private static void CollectExchangeKeys(IReadOnlyList<InventoryExchangeView> list, HashSet<string> target, Dictionary<string, int> occurrences)
        {
            if (list == null)
            {
                return;
            }

            for (int i = 0; i < list.Count; i++)
            {
                InventoryExchangeView ex = list[i];
                if (ex != null)
                {
                    target.Add(MakeUniqueKey("x:" + (ex.From ?? string.Empty) + "\u001f" + (ex.To ?? string.Empty), occurrences));
                }
            }
        }

        private string GetSearchQuery(InventoryTab tab)
        {
            string value;
            return _searchByTab.TryGetValue(tab, out value) && value != null ? value : string.Empty;
        }

        private string GetSelectedCategory(InventoryTab tab)
        {
            string value;
            return _categoryByTab.TryGetValue(tab, out value) && value != null ? value : FilterAllKey;
        }

        private string BuildEmptyListMessage(bool hasActiveFilter)
        {
            if (hasActiveFilter)
            {
                return "无符合筛选条件的条目";
            }

            if (_activeTab == InventoryTab.Wallet)
            {
                return "暂无财帛与兑换条目";
            }

            if (_activeTab == InventoryTab.Items)
            {
                return "行囊暂无物品";
            }

            return "暂无暂存包裹";
        }

        private static bool ValidateQuantity(long quantity, long max, out string errorMessage)
        {
            if (max < 1L)
            {
                errorMessage = "当前单次上限不足，无法执行。";
                return false;
            }

            if (quantity < 1L)
            {
                errorMessage = "数量须为正整数（至少为 1）。";
                return false;
            }

            if (quantity > max)
            {
                errorMessage = "超出本次上限（最多 " + max + "）。";
                return false;
            }

            errorMessage = null;
            return true;
        }

        private static bool HasAnyValidChoice(IReadOnlyList<InventoryChoiceView> choices)
        {
            if (choices == null)
            {
                return false;
            }

            for (int i = 0; i < choices.Count; i++)
            {
                InventoryChoiceView c = choices[i];
                if (c != null && !string.IsNullOrEmpty(c.Id))
                {
                    return true;
                }
            }

            return false;
        }

        private static InventoryChoiceView FindValidChoice(IReadOnlyList<InventoryChoiceView> choices, string choiceId)
        {
            if (choices == null || string.IsNullOrEmpty(choiceId))
            {
                return null;
            }

            for (int i = 0; i < choices.Count; i++)
            {
                InventoryChoiceView c = choices[i];
                if (c != null && string.Equals(c.Id, choiceId, StringComparison.Ordinal))
                {
                    return c;
                }
            }

            return null;
        }

        private static string MakeUniqueKey(string baseKey, Dictionary<string, int> occurrences)
        {
            int count;
            if (!occurrences.TryGetValue(baseKey, out count))
            {
                occurrences[baseKey] = 1;
                return baseKey;
            }

            occurrences[baseKey] = count + 1;
            return baseKey + "#" + count;
        }

        private static int CountNonNull<T>(IReadOnlyList<T> list) where T : class
        {
            if (list == null)
            {
                return 0;
            }

            int count = 0;
            for (int i = 0; i < list.Count; i++)
            {
                if (list[i] != null)
                {
                    count++;
                }
            }

            return count;
        }

        private static string SafeText(string value, string fallback)
        {
            return string.IsNullOrEmpty(value) ? fallback : value;
        }

        private static void SetVisible(VisualElement element, bool visible)
        {
            SetClass(element, HiddenClass, !visible);
        }

        private static void SetClass(VisualElement element, string className, bool active)
        {
            if (active)
            {
                element.AddToClassList(className);
            }
            else
            {
                element.RemoveFromClassList(className);
            }
        }
    }
}
