using System;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.Generals.Archive
{
    public sealed class GeneralArchiveEntry : IDisposable
    {
        private const string RosterScrollName = "generalsRosterScroll";
        private const string OpenButtonName = "generalArchiveOpenButton";
        private const string OpenButtonText = "武将图鉴";
        private const string OpenButtonClassName = "general-archive-entry";
        private const string StyleSheetResourcePath = "SanguoGeneralArchive";

        private Button _button;
        private readonly bool _ownsButton;
        private StyleSheet _addedStyleSheet;
        private bool _disposed;

        public event Action OpenRequested;

        private GeneralArchiveEntry(Button button, bool ownsButton, StyleSheet addedStyleSheet)
        {
            _button = button;
            _ownsButton = ownsButton;
            _addedStyleSheet = addedStyleSheet;
            _button.userData = this;
            _button.clicked += HandleButtonClicked;
        }

        public static GeneralArchiveEntry Attach(VisualElement root)
        {
            if (root == null)
            {
                return null;
            }

            ScrollView rosterScroll = root.Q<ScrollView>(RosterScrollName);
            if (rosterScroll == null || rosterScroll.parent == null)
            {
                return null;
            }

            VisualElement host = rosterScroll.parent;
            Button button = host.Q<Button>(OpenButtonName);

            if (button != null && button.userData is GeneralArchiveEntry existingEntry && !existingEntry._disposed)
            {
                return existingEntry;
            }

            bool ownsButton = button == null;
            if (ownsButton)
            {
                button = new Button
                {
                    name = OpenButtonName,
                    text = OpenButtonText,
                    focusable = true
                };
                button.AddToClassList(OpenButtonClassName);

                int scrollIndex = host.IndexOf(rosterScroll);
                if (scrollIndex >= 0 && scrollIndex + 1 <= host.childCount)
                {
                    host.Insert(scrollIndex + 1, button);
                }
                else
                {
                    host.Add(button);
                }
            }
            else
            {
                if (string.IsNullOrEmpty(button.text))
                {
                    button.text = OpenButtonText;
                }

                button.focusable = true;

                if (!button.ClassListContains(OpenButtonClassName))
                {
                    button.AddToClassList(OpenButtonClassName);
                }
            }

            StyleSheet styleSheet = Resources.Load<StyleSheet>(StyleSheetResourcePath);
            StyleSheet addedStyleSheet = null;
            if (styleSheet != null && !button.styleSheets.Contains(styleSheet))
            {
                button.styleSheets.Add(styleSheet);
                addedStyleSheet = styleSheet;
            }

            return new GeneralArchiveEntry(button, ownsButton, addedStyleSheet);
        }

        public void Dispose()
        {
            if (_disposed)
            {
                return;
            }

            _disposed = true;
            OpenRequested = null;

            if (_button != null)
            {
                _button.clicked -= HandleButtonClicked;

                if (ReferenceEquals(_button.userData, this))
                {
                    _button.userData = null;
                }

                if (_addedStyleSheet != null && _button.styleSheets.Contains(_addedStyleSheet))
                {
                    _button.styleSheets.Remove(_addedStyleSheet);
                }

                if (_ownsButton)
                {
                    _button.RemoveFromHierarchy();
                }

                _button = null;
            }

            _addedStyleSheet = null;
        }

        private void HandleButtonClicked()
        {
            if (_disposed)
            {
                return;
            }

            OpenRequested?.Invoke();
        }
    }
}
