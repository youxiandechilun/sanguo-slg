using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI
{
    /// <summary>UI Toolkit 指针遮挡判定：点击 HUD 控件或抽屉弹窗时自动拦截，避免误触底层地图拖拽与建筑点击。</summary>
    public static class UiPointerUtility
    {
        public static bool IsScreenPointOverUi(UIDocument document, Vector2 screenPosition)
        {
            if (document == null) return false;
            var root = document.rootVisualElement;
            if (root == null || root.panel == null) return false;

            Vector2 flipped = new Vector2(screenPosition.x, Screen.height - screenPosition.y);
            Vector2 panelPos = RuntimePanelUtils.ScreenToPanel(root.panel, flipped);
            VisualElement picked = root.panel.Pick(panelPos);
            return picked != null && picked.pickingMode == PickingMode.Position;
        }
    }
}
