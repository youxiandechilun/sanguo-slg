using System;
using System.Collections.Generic;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI
{
    public sealed class GeneralBondHeroChip
    {
        public int GeneralId;
        public string Name;
        public int Stars;
        public int Level;
        public bool Owned;
    }

    public sealed class GeneralBondCardData
    {
        public string Id;
        public string Name;
        public int ActiveStars;
        public bool IsActive;
        public string StatusText;
        public string SummaryLine;
        public GeneralBondHeroChip PrimaryHero;
        public GeneralBondHeroChip PartnerHero;
        public string[] TierLines; // 1~5 星羁绊加成文本
    }

    /// <summary>
    /// 武将第二层「羁绊」精工视图（参考图 3 列表 + 图 4 详情弹窗）：
    /// - 横向暗古铜卷轴卡片，含双将头像框、星级、激活态与右侧雕花「查看」按钮；
    /// - 点击「查看」弹出 1~5 星全档位羁绊详情浮层；
    /// - 全部滚动条隐形。
    /// </summary>
    public sealed class GeneralBondView : VisualElement
    {
        private readonly ScrollView _scroll;
        private readonly VisualElement _listHost;
        private readonly VisualElement _modalOverlay;
        private readonly Label _modalBondName;
        private readonly VisualElement _modalHeroesCol;
        private readonly VisualElement _modalTiersBox;
        private readonly Label _modalFootHint;
        private readonly Button _modalConfirmBtn;

        public GeneralBondView()
        {
            name = "generalBondView";
            AddToClassList("gen-bond-root");

            _scroll = new ScrollView(ScrollViewMode.Vertical)
            {
                verticalScrollerVisibility = ScrollerVisibility.Hidden,
                horizontalScrollerVisibility = ScrollerVisibility.Hidden,
                touchScrollBehavior = ScrollView.TouchScrollBehavior.Elastic
            };
            _scroll.AddToClassList("gen-bond-scroll");
            _listHost = new VisualElement();
            _listHost.AddToClassList("gen-bond-list");
            _scroll.Add(_listHost);
            Add(_scroll);

            // 图 4 同款羁绊详情小弹窗
            _modalOverlay = new VisualElement { name = "generalBondDetailModal" };
            _modalOverlay.AddToClassList("gen-bond-modal-overlay");
            _modalOverlay.style.display = DisplayStyle.None;

            var modalWin = new VisualElement();
            modalWin.AddToClassList("gen-bond-modal-win");

            var modalTop = new VisualElement();
            modalTop.AddToClassList("gen-bond-modal-top");
            var modalTag = new VisualElement();
            modalTag.AddToClassList("gen-bond-name-tag");
            _modalBondName = new Label("同僚之谊");
            _modalBondName.AddToClassList("gen-bond-name-text");
            modalTag.Add(_modalBondName);
            var closeX = new Button(HideModal) { text = "X" };
            closeX.AddToClassList("gen-bond-modal-close");
            modalTop.Add(modalTag);
            modalTop.Add(closeX);
            modalWin.Add(modalTop);

            _modalHeroesCol = new VisualElement();
            _modalHeroesCol.AddToClassList("gen-bond-modal-heroes");
            modalWin.Add(_modalHeroesCol);

            _modalTiersBox = new VisualElement();
            _modalTiersBox.AddToClassList("gen-bond-modal-tiers");
            modalWin.Add(_modalTiersBox);

            var modalFoot = new VisualElement();
            modalFoot.AddToClassList("gen-bond-modal-foot");
            _modalFootHint = new Label("集齐双将自动激活，按较低星级生效");
            _modalFootHint.AddToClassList("gen-bond-modal-hint");
            _modalConfirmBtn = new Button(HideModal) { text = "确定" };
            _modalConfirmBtn.AddToClassList("gen-d2-gold-btn");
            _modalConfirmBtn.AddToClassList("gen-bond-modal-btn");
            modalFoot.Add(_modalFootHint);
            modalFoot.Add(_modalConfirmBtn);
            modalWin.Add(modalFoot);

            _modalOverlay.Add(modalWin);
            Add(_modalOverlay);
        }

        public void Show(IReadOnlyList<GeneralBondCardData> cards, string emptyHint = null)
        {
            HideModal();
            _listHost.Clear();
            if (cards == null || cards.Count == 0)
            {
                var empty = new Label(string.IsNullOrWhiteSpace(emptyHint) ? "该武将暂无专属羁绊关系" : emptyHint);
                empty.AddToClassList("gen-d2-sub-hint");
                empty.style.marginTop = 24f;
                empty.style.unityTextAlign = TextAnchor.MiddleCenter;
                _listHost.Add(empty);
                return;
            }

            for (int i = 0; i < cards.Count; i++)
            {
                var cardData = cards[i];
                if (cardData == null) continue;
                _listHost.Add(BuildBondCard(cardData));
            }
        }

        private VisualElement BuildBondCard(GeneralBondCardData data)
        {
            var card = new VisualElement();
            card.AddToClassList("gen-bond-card");
            if (data.IsActive) card.AddToClassList("gen-bond-card--active");

            var leftCol = new VisualElement { pickingMode = PickingMode.Ignore };
            leftCol.AddToClassList("gen-bond-card-left");

            // 顶行：左斜切铭牌 + 右侧激活态红/绿字（名称与摘要同属 leftCol 以兼容查询）
            var nameLbl = new Label(data.Name ?? "武将羁绊") { pickingMode = PickingMode.Ignore };
            nameLbl.AddToClassList("gen-bond-name-tag");
            nameLbl.AddToClassList("gen-bond-name-text");

            var statusLbl = new Label(string.IsNullOrWhiteSpace(data.StatusText) ? (data.IsActive ? $"已激活 {data.ActiveStars}星" : "未激活") : data.StatusText)
            {
                pickingMode = PickingMode.Ignore
            };
            statusLbl.AddToClassList("gen-bond-status");
            statusLbl.AddToClassList(data.IsActive ? "gen-bond-status--on" : "gen-bond-status--off");
            statusLbl.style.position = Position.Absolute;
            statusLbl.style.left = 188f;
            statusLbl.style.top = 6f;

            leftCol.Add(nameLbl);
            leftCol.Add(statusLbl);

            // 中行：双将方形头像框
            var avatarsRow = new VisualElement { pickingMode = PickingMode.Ignore };
            avatarsRow.AddToClassList("gen-bond-avatars-row");
            avatarsRow.style.marginTop = 10f;
            if (data.PrimaryHero != null) avatarsRow.Add(BuildHeroSquare(data.PrimaryHero, compact: true));
            if (data.PartnerHero != null) avatarsRow.Add(BuildHeroSquare(data.PartnerHero, compact: true));
            leftCol.Add(avatarsRow);

            // 底行：羁绊加成摘要
            var summaryLbl = new Label(data.SummaryLine ?? string.Empty) { pickingMode = PickingMode.Ignore };
            summaryLbl.AddToClassList("gen-bond-summary");
            leftCol.Add(summaryLbl);

            card.Add(leftCol);

            // 右侧：雕花金框「查看」按钮
            var inspectBtn = new Button(() => ShowModal(data)) { text = "查看" };
            inspectBtn.AddToClassList("gen-d2-gold-btn");
            inspectBtn.AddToClassList("gen-bond-view-btn");
            card.Add(inspectBtn);

            if (data.IsActive)
            {
                var dot = new VisualElement { pickingMode = PickingMode.Ignore };
                dot.AddToClassList("gen-bond-corner-dot");
                card.Add(dot);
            }

            return card;
        }

        private void ShowModal(GeneralBondCardData data)
        {
            if (data == null) return;
            _modalBondName.text = data.Name ?? "武将羁绊";
            _modalHeroesCol.Clear();

            if (data.PrimaryHero != null)
            {
                _modalHeroesCol.Add(BuildModalHeroBlock(data.PrimaryHero));
            }
            if (data.PartnerHero != null)
            {
                _modalHeroesCol.Add(BuildModalHeroBlock(data.PartnerHero));
            }

            _modalTiersBox.Clear();
            if (data.TierLines != null && data.TierLines.Length > 0)
            {
                for (int i = 0; i < data.TierLines.Length; i++)
                {
                    var line = new Label(data.TierLines[i]);
                    line.AddToClassList("gen-bond-tier-line");
                    if (data.IsActive && i + 1 == data.ActiveStars)
                        line.AddToClassList("gen-bond-tier-line--active");
                    _modalTiersBox.Add(line);
                }
            }
            else
            {
                var fallback = new Label(data.SummaryLine ?? "拥有双方武将后即可激活羁绊加成");
                fallback.AddToClassList("gen-bond-tier-line");
                _modalTiersBox.Add(fallback);
            }

            _modalFootHint.text = data.IsActive
                ? $"当前已激活 {data.ActiveStars} 星羁绊（随双方较低星级自动提升）"
                : "集齐羁绊双方武将后自动激活，无需同时上阵";
            _modalOverlay.style.display = DisplayStyle.Flex;
        }

        private void HideModal()
        {
            _modalOverlay.style.display = DisplayStyle.None;
        }

        private static VisualElement BuildModalHeroBlock(GeneralBondHeroChip hero)
        {
            var block = new VisualElement { pickingMode = PickingMode.Ignore };
            block.AddToClassList("gen-bond-modal-hero-item");
            var nameLbl = new Label(hero.Name ?? "未知武将") { pickingMode = PickingMode.Ignore };
            nameLbl.AddToClassList("gen-bond-modal-hero-name");
            if (!hero.Owned) nameLbl.AddToClassList("gen-bond-modal-hero-name--locked");
            block.Add(nameLbl);
            block.Add(BuildHeroSquare(hero, compact: false));
            return block;
        }

        private static VisualElement BuildHeroSquare(GeneralBondHeroChip hero, bool compact)
        {
            var frame = new VisualElement { pickingMode = PickingMode.Ignore };
            frame.AddToClassList(compact ? "gen-bond-avatar-sm" : "gen-bond-avatar-lg");
            if (!hero.Owned) frame.AddToClassList("gen-bond-avatar--locked");

            var img = new VisualElement { pickingMode = PickingMode.Ignore };
            img.AddToClassList("gen-bond-avatar-img");
            if (hero.GeneralId > 0) GeneralPortraitView.ApplyRosterAvatar(img, hero.GeneralId);
            frame.Add(img);

            if (hero.Owned && hero.Level > 0)
            {
                var lv = new Label(hero.Level.ToString()) { pickingMode = PickingMode.Ignore };
                lv.AddToClassList("gen-bond-avatar-lv");
                frame.Add(lv);
            }
            else if (!hero.Owned)
            {
                var lockTag = new Label("未拥有") { pickingMode = PickingMode.Ignore };
                lockTag.AddToClassList("gen-bond-avatar-lock");
                frame.Add(lockTag);
            }

            var starRow = new VisualElement { pickingMode = PickingMode.Ignore };
            starRow.AddToClassList("gen-bond-avatar-stars");
            int stars = hero.Owned ? Mathf.Clamp(hero.Stars, 1, 5) : 0;
            for (int i = 0; i < 5; i++)
            {
                var s = new VisualElement { pickingMode = PickingMode.Ignore };
                s.AddToClassList("gen-bond-mini-star");
                s.AddToClassList(i < stars ? "gen-star-on" : "gen-star-off");
                starRow.Add(s);
            }
            frame.Add(starRow);
            return frame;
        }
    }
}
