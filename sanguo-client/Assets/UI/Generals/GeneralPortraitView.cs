using System.Collections.Generic;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI
{
    internal sealed class GeneralPortraitView
    {
        private const string PlaceholderClass = "gen-d2-hero-placeholder";
        private const string PlaceholderCenterClass = "gen-d2-placeholder-center";

        private static readonly Dictionary<int, Texture2D> AvatarCache = new Dictionary<int, Texture2D>();
        private static readonly Dictionary<int, Texture2D> PortraitCache = new Dictionary<int, Texture2D>();

        private readonly VisualElement _portrait;
        private readonly VisualElement _placeholderCenter;

        private bool _hasSelectedHero;
        private int _selectedHeroId;
        private RenderTexture _dynamicTexture;

        public GeneralPortraitView(VisualElement portrait)
        {
            _portrait = portrait;
            if (_portrait == null)
            {
                return;
            }

            _placeholderCenter = _portrait.Q<VisualElement>(className: PlaceholderCenterClass);
            _portrait.RemoveFromClassList("gen-portrait-spear");
            _portrait.RemoveFromClassList("gen-portrait-shield");
            _portrait.RemoveFromClassList("gen-portrait-cav");
            _portrait.RemoveFromClassList("gen-portrait-archer");
        }

        public static void ApplyRosterAvatar(VisualElement avatarElement, int heroId)
        {
            if (avatarElement == null)
            {
                return;
            }

            Texture2D texture = GetAvatarTexture(heroId);
            if (texture != null)
            {
                avatarElement.style.backgroundImage = new StyleBackground(texture);
            }
            else
            {
                avatarElement.style.backgroundImage = StyleKeyword.Null;
            }
        }

        public void ShowHero(int heroId)
        {
            if (!_hasSelectedHero || _selectedHeroId != heroId)
            {
                _selectedHeroId = heroId;
                _hasSelectedHero = true;
                _dynamicTexture = null;
            }

            ApplyCurrentVisual();
        }

        public void SetDynamicTexture(RenderTexture livePortraitRt)
        {
            _dynamicTexture = livePortraitRt;
            ApplyCurrentVisual();
        }

        private void ApplyCurrentVisual()
        {
            if (_portrait == null)
            {
                return;
            }

            if (_dynamicTexture != null)
            {
                _portrait.style.backgroundImage = Background.FromRenderTexture(_dynamicTexture);
                SetPlaceholderVisible(false);
                return;
            }

            Texture2D staticTexture = _hasSelectedHero ? GetPortraitTexture(_selectedHeroId) : null;
            if (staticTexture != null)
            {
                _portrait.style.backgroundImage = new StyleBackground(staticTexture);
                SetPlaceholderVisible(false);
                return;
            }

            _portrait.style.backgroundImage = StyleKeyword.Null;
            SetPlaceholderVisible(true);
        }

        private void SetPlaceholderVisible(bool visible)
        {
            if (visible)
            {
                _portrait.AddToClassList(PlaceholderClass);
                if (_placeholderCenter != null)
                {
                    _placeholderCenter.style.display = StyleKeyword.Null;
                }
            }
            else
            {
                _portrait.RemoveFromClassList(PlaceholderClass);
                if (_placeholderCenter != null)
                {
                    _placeholderCenter.style.display = DisplayStyle.None;
                }
            }
        }

        private static Texture2D GetAvatarTexture(int heroId)
        {
            if (AvatarCache.TryGetValue(heroId, out Texture2D cached))
            {
                return cached;
            }

            string resourcePath = GetAvatarResourcePath(heroId);
            if (resourcePath == null)
            {
                return null;
            }

            Texture2D texture = Sanguo.App.HotUpdate.HotUpdateAssetProvider.LoadTexture(resourcePath);
            AvatarCache[heroId] = texture;
            return texture;
        }

        private static Texture2D GetPortraitTexture(int heroId)
        {
            if (PortraitCache.TryGetValue(heroId, out Texture2D cached))
            {
                return cached;
            }

            string resourcePath = GetPortraitResourcePath(heroId);
            if (resourcePath == null)
            {
                return null;
            }

            Texture2D texture = Sanguo.App.HotUpdate.HotUpdateAssetProvider.LoadTexture(resourcePath);
            PortraitCache[heroId] = texture;
            return texture;
        }

        private static string GetAvatarResourcePath(int heroId)
        {
            switch (heroId)
            {
                case 3201:
                    return "GeneralPortraits/avatar_3201";
                case 3401:
                    return "GeneralPortraits/avatar_3401";
                default:
                    return null;
            }
        }

        private static string GetPortraitResourcePath(int heroId)
        {
            switch (heroId)
            {
                case 3201:
                    return "GeneralPortraits/portrait_3201";
                case 3401:
                    return "GeneralPortraits/portrait_3401";
                default:
                    return null;
            }
        }
    }
}
