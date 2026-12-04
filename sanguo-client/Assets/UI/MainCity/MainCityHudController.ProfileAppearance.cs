using System.Linq;
using Sanguo.Domains.Account;
using UnityEngine.UIElements;

namespace Sanguo.UI
{
    public sealed partial class MainCityHudController
    {
        private void ApplyProfileAppearance(ProfileAppearance state)
        {
            var frame = _root?.Q<VisualElement>("portraitFrame");
            var selected = state?.FrameId;
            frame?.EnableInClassList("profile-frame--bronze", selected is not ("campaign" or "imperial"));
            frame?.EnableInClassList("profile-frame--campaign", selected == "campaign");
            frame?.EnableInClassList("profile-frame--imperial", selected == "imperial");
            var title = _root?.Q<Label>("lordTitleLabel");
            if (title != null)
            {
                title.text = state?.Titles.FirstOrDefault(option => option.Id == state.TitleId)?.Name ?? string.Empty;
                SetVisible(title, title.text.Length > 0);
            }
        }
    }
}
