using System;
using System.Collections.Generic;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Profile
{
    internal sealed class ProfileAvatarPicker : VisualElement, IDisposable
    {
        private const float RowHeight = 44f;
        private const float MaxListHeight = 170f;
        private const float ThumbnailSize = 32f;
        private const string HeadingText = "更换头像";
        private const string CurrentMarkerText = "当前头像";
        private const string ApplyButtonText = "确认更换";

        private readonly VisualElement _wrapper;
        private readonly ListView _listView;
        private readonly Button _applyButton;
        private readonly List<ProfileAvatarChoice> _options = new List<ProfileAvatarChoice>();

        private string _authoritativeSelectedId = string.Empty;
        private string _draftSelectedId = string.Empty;
        private bool _hasInitialized;
        private bool _suppressSelectionEvents;
        private bool _disposed;

        public event Action<string> Requested;

        public ProfileAvatarPicker()
        {
            style.display = DisplayStyle.None;
            style.width = Length.Percent(100f);

            _wrapper = new VisualElement
            {
                name = "profileAvatarPickerWrapper"
            };
            _wrapper.style.flexDirection = FlexDirection.Column;
            _wrapper.style.width = Length.Percent(100f);
            _wrapper.style.marginTop = 8f;

            var heading = new Label(HeadingText);
            heading.AddToClassList("player-hub-heading");
            heading.style.marginBottom = 6f;
            heading.style.unityTextAlign = TextAnchor.MiddleLeft;
            _wrapper.Add(heading);

            _listView = new ListView
            {
                name = "profileAvatarList",
                itemsSource = _options,
                virtualizationMethod = CollectionVirtualizationMethod.FixedHeight,
                fixedItemHeight = RowHeight,
                selectionType = SelectionType.Single,
                makeItem = MakeRow,
                bindItem = BindRow,
                unbindItem = UnbindRow
            };
            _listView.AddToClassList("player-hub-list");
            _listView.style.width = Length.Percent(100f);
            _listView.style.maxHeight = MaxListHeight;
            _listView.style.borderTopWidth = 1f;
            _listView.style.borderRightWidth = 1f;
            _listView.style.borderBottomWidth = 1f;
            _listView.style.borderLeftWidth = 1f;
            _listView.style.borderTopLeftRadius = 4f;
            _listView.style.borderTopRightRadius = 4f;
            _listView.style.borderBottomLeftRadius = 4f;
            _listView.style.borderBottomRightRadius = 4f;
            _listView.selectionChanged += OnSelectionChanged;
            _wrapper.Add(_listView);

            _applyButton = new Button
            {
                name = "profileAvatarApplyButton",
                text = ApplyButtonText
            };
            _applyButton.AddToClassList("player-hub-button");
            _applyButton.AddToClassList("player-hub-button--primary");
            _applyButton.style.alignSelf = Align.FlexEnd;
            _applyButton.style.marginTop = 8f;
            _applyButton.clicked += OnApplyClicked;
            _applyButton.SetEnabled(false);
            _wrapper.Add(_applyButton);

            Add(_wrapper);
        }

        public void Show(IReadOnlyList<ProfileAvatarChoice> options)
        {
            if (_disposed)
            {
                return;
            }

            _options.Clear();
            string nextAuthoritativeId = string.Empty;

            if (options != null && options.Count > 0)
            {
                var seenIds = new HashSet<string>(StringComparer.Ordinal);
                for (int i = 0; i < options.Count; i++)
                {
                    ProfileAvatarChoice option = options[i];
                    if (option == null || string.IsNullOrWhiteSpace(option.Id))
                    {
                        continue;
                    }

                    if (!seenIds.Add(option.Id))
                    {
                        continue;
                    }

                    _options.Add(option);
                    if (string.IsNullOrEmpty(nextAuthoritativeId) && option.IsSelected)
                    {
                        nextAuthoritativeId = option.Id;
                    }
                }
            }

            if (_options.Count == 0)
            {
                _authoritativeSelectedId = string.Empty;
                _draftSelectedId = string.Empty;
                _hasInitialized = true;

                style.display = DisplayStyle.None;
                SyncListSelection(-1);
                _listView.RefreshItems();
                UpdateApplyButtonState();
                return;
            }

            bool authoritativeChanged = !_hasInitialized ||
                                        !string.Equals(_authoritativeSelectedId, nextAuthoritativeId, StringComparison.Ordinal);

            _authoritativeSelectedId = nextAuthoritativeId;
            _hasInitialized = true;

            if (authoritativeChanged)
            {
                _draftSelectedId = _authoritativeSelectedId;
            }
            else if (!string.IsNullOrEmpty(_draftSelectedId) && FindIndexById(_draftSelectedId) < 0)
            {
                _draftSelectedId = _authoritativeSelectedId;
            }

            style.display = DisplayStyle.Flex;
            _listView.style.height = Mathf.Min(MaxListHeight, _options.Count * RowHeight + 4f);
            _listView.RefreshItems();

            int targetIndex = FindIndexById(_draftSelectedId);
            SyncListSelection(targetIndex);
            UpdateApplyButtonState();
        }

        public void Dispose()
        {
            if (_disposed)
            {
                return;
            }

            _disposed = true;
            Requested = null;

            _listView.selectionChanged -= OnSelectionChanged;
            _applyButton.clicked -= OnApplyClicked;

            _listView.itemsSource = null;
            _listView.makeItem = null;
            _listView.bindItem = null;
            _listView.unbindItem = null;

            _options.Clear();
            _authoritativeSelectedId = string.Empty;
            _draftSelectedId = string.Empty;
            _applyButton.SetEnabled(false);
        }

        private VisualElement MakeRow()
        {
            var row = new VisualElement();
            row.style.flexDirection = FlexDirection.Row;
            row.style.alignItems = Align.Center;
            row.style.height = RowHeight;
            row.style.paddingLeft = 8f;
            row.style.paddingRight = 8f;
            row.style.paddingTop = 4f;
            row.style.paddingBottom = 4f;

            var icon = new Image
            {
                scaleMode = ScaleMode.ScaleToFit
            };
            icon.style.width = ThumbnailSize;
            icon.style.height = ThumbnailSize;
            icon.style.flexShrink = 0f;
            icon.style.marginRight = 8f;
            icon.style.display = DisplayStyle.None;
            row.Add(icon);

            var label = new Label();
            label.style.flexGrow = 1f;
            label.style.flexShrink = 1f;
            label.style.unityTextAlign = TextAnchor.MiddleLeft;
            label.style.overflow = Overflow.Hidden;
            label.style.textOverflow = TextOverflow.Ellipsis;
            label.style.whiteSpace = WhiteSpace.NoWrap;
            label.style.color = new Color(0.94f, 0.89f, 0.78f, 1f);
            label.style.fontSize = 13f;
            row.Add(label);

            var currentMarker = new Label();
            currentMarker.AddToClassList("player-hub-caption");
            currentMarker.style.flexShrink = 0f;
            currentMarker.style.marginLeft = 8f;
            currentMarker.style.unityTextAlign = TextAnchor.MiddleRight;
            currentMarker.style.display = DisplayStyle.None;
            row.Add(currentMarker);

            row.userData = new RowElements(icon, label, currentMarker);
            return row;
        }

        private void BindRow(VisualElement element, int index)
        {
            if (element == null || !(element.userData is RowElements refs))
            {
                return;
            }

            if (index < 0 || index >= _options.Count)
            {
                UnbindRow(element, index);
                return;
            }

            ProfileAvatarChoice option = _options[index];
            var texture = option.Texture;
            if (texture != null)
            {
                refs.Icon.image = texture;
                refs.Icon.style.display = DisplayStyle.Flex;
            }
            else
            {
                refs.Icon.image = null;
                refs.Icon.style.display = DisplayStyle.None;
            }

            refs.Label.text = !string.IsNullOrWhiteSpace(option.Label) ? option.Label : option.Id;

            if (option.IsSelected)
            {
                refs.CurrentMarker.text = CurrentMarkerText;
                refs.CurrentMarker.style.display = DisplayStyle.Flex;
            }
            else
            {
                refs.CurrentMarker.text = string.Empty;
                refs.CurrentMarker.style.display = DisplayStyle.None;
            }
        }

        private void UnbindRow(VisualElement element, int index)
        {
            if (element == null || !(element.userData is RowElements refs))
            {
                return;
            }

            refs.Icon.image = null;
            refs.Icon.style.display = DisplayStyle.None;
            refs.Label.text = string.Empty;
            refs.CurrentMarker.text = string.Empty;
            refs.CurrentMarker.style.display = DisplayStyle.None;
        }

        private void OnSelectionChanged(IEnumerable<object> selectedItems)
        {
            if (_suppressSelectionEvents || _disposed || !enabledInHierarchy || !_wrapper.enabledInHierarchy)
            {
                return;
            }

            string pickedId = string.Empty;
            if (selectedItems != null)
            {
                foreach (object item in selectedItems)
                {
                    if (item is ProfileAvatarChoice choice &&
                        !string.IsNullOrWhiteSpace(choice.Id) &&
                        FindIndexById(choice.Id) >= 0)
                    {
                        pickedId = choice.Id;
                        break;
                    }
                }
            }

            _draftSelectedId = pickedId;
            UpdateApplyButtonState();
        }

        private void OnApplyClicked()
        {
            if (_disposed || !enabledInHierarchy || !_wrapper.enabledInHierarchy)
            {
                return;
            }

            if (!TryGetApplicableChoice(out ProfileAvatarChoice selectedChoice))
            {
                UpdateApplyButtonState();
                return;
            }

            Requested?.Invoke(selectedChoice.Id);
        }

        private void SyncListSelection(int index)
        {
            _suppressSelectionEvents = true;
            try
            {
                _listView.ClearSelection();
                if (index >= 0 && index < _options.Count)
                {
                    _listView.SetSelection(index);
                }
            }
            finally
            {
                _suppressSelectionEvents = false;
            }
        }

        private void UpdateApplyButtonState()
        {
            _applyButton.SetEnabled(TryGetApplicableChoice(out _));
        }

        private bool TryGetApplicableChoice(out ProfileAvatarChoice selectedChoice)
        {
            selectedChoice = null;
            if (_disposed || _options.Count == 0 || string.IsNullOrWhiteSpace(_draftSelectedId))
            {
                return false;
            }

            int index = FindIndexById(_draftSelectedId);
            if (index < 0)
            {
                return false;
            }

            ProfileAvatarChoice candidate = _options[index];
            if (candidate == null ||
                string.IsNullOrWhiteSpace(candidate.Id) ||
                candidate.IsSelected ||
                string.Equals(candidate.Id, _authoritativeSelectedId, StringComparison.Ordinal))
            {
                return false;
            }

            selectedChoice = candidate;
            return true;
        }

        private int FindIndexById(string id)
        {
            if (string.IsNullOrWhiteSpace(id))
            {
                return -1;
            }

            for (int i = 0; i < _options.Count; i++)
            {
                if (string.Equals(_options[i].Id, id, StringComparison.Ordinal))
                {
                    return i;
                }
            }

            return -1;
        }

        private sealed class RowElements
        {
            public readonly Image Icon;
            public readonly Label Label;
            public readonly Label CurrentMarker;

            public RowElements(Image icon, Label label, Label currentMarker)
            {
                Icon = icon;
                Label = label;
                CurrentMarker = currentMarker;
            }
        }
    }
}
