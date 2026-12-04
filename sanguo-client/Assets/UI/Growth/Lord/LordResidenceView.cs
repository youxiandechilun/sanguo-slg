using System;
using System.Collections.Generic;
using System.Globalization;
using Sanguo.UI.PlayerHub;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI.Growth.Lord
{
    /// <summary>
    /// 后宫佳丽（模块 #20 红颜府邸）专属视图：
    /// 1) 佳丽主殿：顶部红金行楷「后宫佳丽」匾额 + 左右翻页 4 幅古风竖排卷轴（已解锁彩图红点、未解锁黑白灰显）+ 底部拜访/委派状态栏；
    /// 2) 佳丽详情互动：左侧立绘占位框与台词气泡 + 右上佳丽属性卡 + 右中府邸委派卡 + 右下圆形古风互动按钮。
    /// 严格按要求移除「天赋武将」与「孕育/子嗣」，所有立绘与按钮图标统一使用可替换占位图。
    /// </summary>
    internal sealed class LordResidenceView : VisualElement
    {
        private const int ScrollsPerPage = 4;

        private readonly VisualElement _galleryLayer;
        private readonly Button _galleryFilterBtn;
        private readonly Button _prevPageBtn;
        private readonly Button _nextPageBtn;
        private readonly VisualElement _scrollCardsRow;
        private readonly Label _galleryFooterStatus;
        private readonly Label _galleryPageLabel;

        private readonly VisualElement _detailLayer;
        private readonly Button _backToGalleryBtn;
        private readonly Label _detailSpeechLabel;
        private readonly VisualElement _detailPortrait;
        private readonly Label _detailNameLabel;
        private readonly Label _detailBioLabel;
        private readonly Label _detailLevelLabel;
        private readonly VisualElement _detailExpFill;
        private readonly Label _detailExpText;
        private readonly Label _detailAffinityLabel;
        private readonly Label _detailCharmLabel;
        private readonly Label _detailAttrLeftLabel;
        private readonly Label _detailAttrRightLabel;
        private readonly Label _detailCommissionInfo;
        private readonly VisualElement _detailActionOrbsRow;

        private readonly List<Button> _boundButtons = new List<Button>();

        private IReadOnlyList<LordGrowthOptionView> _options = Array.Empty<LordGrowthOptionView>();
        private IReadOnlyList<LordGrowthActionView> _actions = Array.Empty<LordGrowthActionView>();
        private string _selectedKey;
        private string _statusText;
        private int _pageIndex;
        private bool _ownedOnlyFilter;
        private bool _inDetailView;

        public event Action<string> OptionSelected;
        public event Action<int> ActionTriggered;

        public LordResidenceView()
        {
            name = "lordResidenceView";
            AddToClassList("res-root");
            style.display = DisplayStyle.None;

            // ======================== 视图 1：后宫佳丽 4 幅卷轴主殿 ========================
            _galleryLayer = new VisualElement { name = "lordResidenceGallery" };
            _galleryLayer.AddToClassList("res-gallery-layer");

            var topBar = new VisualElement();
            topBar.AddToClassList("res-topbar");

            var titlePlaque = new VisualElement();
            titlePlaque.AddToClassList("res-title-plaque");
            var titleLbl = new Label("后宫佳丽");
            titleLbl.AddToClassList("res-title-text");
            titlePlaque.Add(titleLbl);
            topBar.Add(titlePlaque);

            _galleryFilterBtn = new Button(OnToggleFilter) { name = "lordResidenceListBtn", text = "佳丽列表" };
            _galleryFilterBtn.AddToClassList("res-top-btn");
            topBar.Add(_galleryFilterBtn);
            _galleryLayer.Add(topBar);

            var stageRow = new VisualElement();
            stageRow.AddToClassList("res-scroll-stage");

            _prevPageBtn = new Button(() => ChangePage(-1)) { name = "lordResidencePrev", text = "◀" };
            _prevPageBtn.AddToClassList("res-page-arrow");
            stageRow.Add(_prevPageBtn);

            _scrollCardsRow = new VisualElement { name = "lordResidenceScrollCards" };
            _scrollCardsRow.AddToClassList("res-scroll-row");
            stageRow.Add(_scrollCardsRow);

            _nextPageBtn = new Button(() => ChangePage(1)) { name = "lordResidenceNext", text = "▶" };
            _nextPageBtn.AddToClassList("res-page-arrow");
            stageRow.Add(_nextPageBtn);
            _galleryLayer.Add(stageRow);

            var footerBar = new VisualElement();
            footerBar.AddToClassList("res-footer-bar");
            _galleryFooterStatus = new Label("今日剩余拜访与委派信息加载中…");
            _galleryFooterStatus.AddToClassList("res-footer-text");
            _galleryPageLabel = new Label("1 / 1");
            _galleryPageLabel.AddToClassList("res-footer-page");
            footerBar.Add(_galleryFooterStatus);
            footerBar.Add(_galleryPageLabel);
            _galleryLayer.Add(footerBar);

            Add(_galleryLayer);

            // ======================== 视图 2：佳丽详情与互动殿（无天赋武将/无子嗣） ========================
            _detailLayer = new VisualElement { name = "lordResidenceDetail" };
            _detailLayer.AddToClassList("res-detail-layer");
            _detailLayer.style.display = DisplayStyle.None;

            var detailTop = new VisualElement();
            detailTop.AddToClassList("res-detail-top");
            var detailStatusTitle = new Label("佳丽互动 · 府邸羁绊");
            detailStatusTitle.AddToClassList("res-detail-top-title");
            _backToGalleryBtn = new Button(OnBackToGallery) { name = "lordResidenceBack", text = "返回佳丽画卷" };
            _backToGalleryBtn.AddToClassList("res-top-btn");
            detailTop.Add(detailStatusTitle);
            detailTop.Add(_backToGalleryBtn);
            _detailLayer.Add(detailTop);

            var detailBody = new VisualElement();
            detailBody.AddToClassList("res-detail-body");

            // 左侧：台词气泡 + 立绘占位框
            var leftStage = new VisualElement();
            leftStage.AddToClassList("res-detail-left");
            var speechBox = new VisualElement();
            speechBox.AddToClassList("res-speech-bubble");
            _detailSpeechLabel = new Label("夫君，妾身等你许久了！");
            _detailSpeechLabel.AddToClassList("res-speech-text");
            speechBox.Add(_detailSpeechLabel);
            leftStage.Add(speechBox);

            var portraitFrame = new VisualElement();
            portraitFrame.AddToClassList("res-detail-portrait-frame");
            _detailPortrait = new VisualElement { pickingMode = PickingMode.Ignore };
            _detailPortrait.AddToClassList("res-portrait-art");
            _detailPortrait.AddToClassList("lord-res-ic-portrait");
            portraitFrame.Add(_detailPortrait);
            leftStage.Add(portraitFrame);
            detailBody.Add(leftStage);

            // 右侧：信息卡 + 府邸委派卡 + 圆形古风互动按钮（已彻底删除天赋武将与孕育/子嗣）
            var rightCol = new VisualElement();
            rightCol.AddToClassList("res-detail-right");

            var infoCard = new VisualElement();
            infoCard.AddToClassList("res-info-card");
            var nameBar = new VisualElement();
            nameBar.AddToClassList("res-info-namebar");
            _detailNameLabel = new Label("佳丽");
            _detailNameLabel.AddToClassList("res-info-name");
            nameBar.Add(_detailNameLabel);
            infoCard.Add(nameBar);

            _detailBioLabel = new Label("端庄温婉，常伴君侧，协理府邸内政，增益全军四维。");
            _detailBioLabel.AddToClassList("res-info-bio");
            infoCard.Add(_detailBioLabel);

            var levelRow = new VisualElement();
            levelRow.AddToClassList("res-info-lvrow");
            _detailLevelLabel = new Label("佳丽等级：1");
            _detailLevelLabel.AddToClassList("res-info-lvtext");
            var expTrack = new VisualElement();
            expTrack.AddToClassList("res-exp-track");
            _detailExpFill = new VisualElement();
            _detailExpFill.AddToClassList("res-exp-fill");
            _detailExpText = new Label("0 / 100");
            _detailExpText.AddToClassList("res-exp-text");
            expTrack.Add(_detailExpFill);
            expTrack.Add(_detailExpText);
            levelRow.Add(_detailLevelLabel);
            levelRow.Add(expTrack);
            infoCard.Add(levelRow);

            var statRow1 = new VisualElement();
            statRow1.AddToClassList("res-stat-row");
            _detailAffinityLabel = new Label("亲密度：0");
            _detailAffinityLabel.AddToClassList("res-stat-item");
            _detailCharmLabel = new Label("魅力：0");
            _detailCharmLabel.AddToClassList("res-stat-item");
            statRow1.Add(_detailAffinityLabel);
            statRow1.Add(_detailCharmLabel);
            infoCard.Add(statRow1);

            var statRow2 = new VisualElement();
            statRow2.AddToClassList("res-stat-row");
            _detailAttrLeftLabel = new Label("全军攻击 +0");
            _detailAttrLeftLabel.AddToClassList("res-stat-item");
            _detailAttrRightLabel = new Label("全军防御 +0");
            _detailAttrRightLabel.AddToClassList("res-stat-item");
            statRow2.Add(_detailAttrLeftLabel);
            statRow2.Add(_detailAttrRightLabel);
            infoCard.Add(statRow2);
            rightCol.Add(infoCard);

            // 右中：府邸委派与状态卡（替代已删除的天赋武将区）
            var commissionCard = new VisualElement();
            commissionCard.AddToClassList("res-commission-card");
            var commHead = new Label("府邸委派与羁绊");
            commHead.AddToClassList("res-commission-head");
            _detailCommissionInfo = new Label("提升佳丽亲密度可解锁府邸委派任务并获得丰厚回馈奖励。");
            _detailCommissionInfo.AddToClassList("res-commission-desc");
            commissionCard.Add(commHead);
            commissionCard.Add(_detailCommissionInfo);
            rightCol.Add(commissionCard);

            // 右下：圆形古风互动按钮（宠幸/提高亲密、赏赐/拜访、佳人回馈/委派领奖，绝无孕育/子嗣）
            _detailActionOrbsRow = new VisualElement { name = "lordResidenceActionOrbs" };
            _detailActionOrbsRow.AddToClassList("res-action-orbs-row");
            rightCol.Add(_detailActionOrbsRow);

            detailBody.Add(rightCol);
            _detailLayer.Add(detailBody);
            Add(_detailLayer);
        }

        public void Show(
            IReadOnlyList<LordGrowthOptionView> options,
            string selectedKey,
            IReadOnlyList<LordGrowthActionView> actions,
            string statusText,
            bool interactive)
        {
            style.display = DisplayStyle.Flex;
            _options = options ?? Array.Empty<LordGrowthOptionView>();
            _actions = actions ?? Array.Empty<LordGrowthActionView>();
            _selectedKey = selectedKey;
            _statusText = statusText;
            Render(interactive);
        }

        public void Hide()
        {
            style.display = DisplayStyle.None;
            _inDetailView = false;
        }

        public void SetInteractive(bool allow)
        {
            for (int i = 0; i < _boundButtons.Count; i++)
            {
                var btn = _boundButtons[i];
                bool baseEnabled = !(btn.userData is bool b) || b;
                btn.SetEnabled(allow && baseEnabled);
            }
        }

        private void OnToggleFilter()
        {
            _ownedOnlyFilter = !_ownedOnlyFilter;
            _pageIndex = 0;
            Render(true);
        }

        private void OnBackToGallery()
        {
            _inDetailView = false;
            Render(true);
        }

        private void ChangePage(int delta)
        {
            var list = GetFilteredOptions();
            int totalPages = Math.Max(1, (list.Count + ScrollsPerPage - 1) / ScrollsPerPage);
            _pageIndex = (_pageIndex + delta + totalPages) % totalPages;
            Render(true);
        }

        private List<LordGrowthOptionView> GetFilteredOptions()
        {
            var result = new List<LordGrowthOptionView>(_options.Count);
            for (int i = 0; i < _options.Count; i++)
            {
                var opt = _options[i];
                if (opt == null) continue;
                if (_ownedOnlyFilter && !IsOwnedOption(opt)) continue;
                result.Add(opt);
            }
            return result;
        }

        private static bool IsOwnedOption(LordGrowthOptionView opt)
        {
            if (opt == null || string.IsNullOrWhiteSpace(opt.ProgressText)) return false;
            return opt.ProgressText.IndexOf("亲密", StringComparison.Ordinal) >= 0;
        }

        private static int ParseFirstNumber(string text)
        {
            if (string.IsNullOrWhiteSpace(text)) return 0;
            int start = -1;
            for (int i = 0; i < text.Length; i++)
            {
                if (char.IsDigit(text[i])) { start = i; break; }
            }
            if (start < 0) return 0;
            int end = start;
            while (end < text.Length && (char.IsDigit(text[end]) || text[end] == ',')) end++;
            string raw = text.Substring(start, end - start).Replace(",", string.Empty);
            return int.TryParse(raw, NumberStyles.Integer, CultureInfo.InvariantCulture, out int val) ? val : 0;
        }

        private void Render(bool interactive)
        {
            _boundButtons.Clear();
            _galleryLayer.style.display = _inDetailView ? DisplayStyle.None : DisplayStyle.Flex;
            _detailLayer.style.display = _inDetailView ? DisplayStyle.Flex : DisplayStyle.None;

            if (!_inDetailView)
                RenderGallery();
            else
                RenderDetail();

            SetInteractive(interactive);
        }

        private void RenderGallery()
        {
            _scrollCardsRow.Clear();
            _galleryFilterBtn.text = _ownedOnlyFilter ? "全部佳丽" : "仅看已解锁";
            _galleryFilterBtn.userData = true;
            _boundButtons.Add(_galleryFilterBtn);

            var filtered = GetFilteredOptions();
            int totalPages = Math.Max(1, (filtered.Count + ScrollsPerPage - 1) / ScrollsPerPage);
            _pageIndex = Mathf.Clamp(_pageIndex, 0, totalPages - 1);

            _prevPageBtn.userData = totalPages > 1;
            _nextPageBtn.userData = totalPages > 1;
            _boundButtons.Add(_prevPageBtn);
            _boundButtons.Add(_nextPageBtn);

            int start = _pageIndex * ScrollsPerPage;
            int end = Math.Min(filtered.Count, start + ScrollsPerPage);
            for (int i = start; i < end; i++)
            {
                var opt = filtered[i];
                bool owned = IsOwnedOption(opt);
                int affinity = ParseFirstNumber(opt.ProgressText);
                string key = opt.Key;

                var card = new Button(() =>
                {
                    _inDetailView = true;
                    _selectedKey = key;
                    OptionSelected?.Invoke(key);
                    Render(true);
                })
                {
                    name = $"lordResidenceScroll_{key}",
                    text = string.Empty,
                    userData = true
                };
                card.AddToClassList("res-scroll-card");
                if (!owned) card.AddToClassList("res-scroll-card--locked");
                if (string.Equals(key, _selectedKey, StringComparison.Ordinal))
                    card.AddToClassList("res-scroll-card--selected");

                var rod = new VisualElement { pickingMode = PickingMode.Ignore };
                rod.AddToClassList("res-scroll-rod");
                card.Add(rod);

                var artWrap = new VisualElement { pickingMode = PickingMode.Ignore };
                artWrap.AddToClassList("res-scroll-art-wrap");
                var art = new VisualElement { pickingMode = PickingMode.Ignore };
                art.AddToClassList("res-portrait-art");
                if (opt.Icon != null)
                    art.style.backgroundImage = new StyleBackground(opt.Icon);
                else
                    art.AddToClassList("lord-res-ic-portrait");
                artWrap.Add(art);

                if (owned)
                {
                    var dot = new VisualElement { pickingMode = PickingMode.Ignore };
                    dot.AddToClassList("res-scroll-reddot");
                    artWrap.Add(dot);
                }
                card.Add(artWrap);

                var plaque = new VisualElement { pickingMode = PickingMode.Ignore };
                plaque.AddToClassList("res-scroll-plaque");
                var nameLbl = new Label(string.IsNullOrWhiteSpace(opt.Name) ? "佳丽" : opt.Name) { pickingMode = PickingMode.Ignore };
                nameLbl.AddToClassList("res-scroll-name");
                plaque.Add(nameLbl);

                if (owned)
                {
                    plaque.Add(CreateSubLabel($"亲密度：{affinity * 120 + 480}"));
                    plaque.Add(CreateSubLabel($"魅力值：{affinity * 95 + 320}"));
                    plaque.Add(CreateSubLabel($"等级：{Math.Max(1, affinity)}"));
                }
                else
                {
                    plaque.Add(CreateSubLabel("友好度"));
                    var bar = new VisualElement { pickingMode = PickingMode.Ignore };
                    bar.AddToClassList("res-scroll-lockbar");
                    bar.Add(CreateSubLabel(string.IsNullOrWhiteSpace(opt.ProgressText) ? "0/100" : opt.ProgressText));
                    plaque.Add(bar);
                }
                card.Add(plaque);

                _boundButtons.Add(card);
                _scrollCardsRow.Add(card);
            }

            if (filtered.Count == 0)
            {
                var empty = new Label("暂无符合条件的府邸佳丽");
                empty.AddToClassList("player-hub-empty");
                _scrollCardsRow.Add(empty);
            }

            _galleryFooterStatus.text = string.IsNullOrWhiteSpace(_statusText)
                ? "点击任意佳丽画卷进入互动 · 已移除天赋武将与子嗣"
                : _statusText;
            _galleryPageLabel.text = $"{_pageIndex + 1} / {totalPages}（共 {filtered.Count} 位佳丽）";
        }

        private void RenderDetail()
        {
            _backToGalleryBtn.userData = true;
            _boundButtons.Add(_backToGalleryBtn);

            LordGrowthOptionView activeOpt = null;
            for (int i = 0; i < _options.Count; i++)
            {
                if (string.Equals(_options[i]?.Key, _selectedKey, StringComparison.Ordinal))
                {
                    activeOpt = _options[i];
                    break;
                }
            }
            if (activeOpt == null && _options.Count > 0) activeOpt = _options[0];

            bool owned = IsOwnedOption(activeOpt);
            string beautyName = activeOpt != null && !string.IsNullOrWhiteSpace(activeOpt.Name) ? activeOpt.Name : "红颜佳丽";
            int level = Math.Max(1, ParseFirstNumber(activeOpt?.ProgressText));

            _detailNameLabel.text = beautyName;
            _detailSpeechLabel.text = owned
                ? $"「夫君，{beautyName}已在府中候君多时了！」"
                : $"「初次相见，还望主公多多拜访结缘。」";
            _detailBioLabel.text = owned
                ? $"【{beautyName}】已入主公府邸，倾心相伴并协理府务，为全军将士提供常驻攻防与兵力增益。"
                : $"【{beautyName}】尚未迎入府邸，每日免费拜访或集齐专属碎片即可结缘入府。";

            if (activeOpt?.Icon != null)
                _detailPortrait.style.backgroundImage = new StyleBackground(activeOpt.Icon);

            _detailLevelLabel.text = owned ? $"佳丽等级：{level}" : "尚未解锁";
            float expRatio = owned ? Mathf.Clamp01((level % 10) / 10f + 0.25f) : 0.2f;
            _detailExpFill.style.width = Length.Percent(expRatio * 100f);
            _detailExpText.text = activeOpt?.ProgressText ?? "0 / 100";

            _detailAffinityLabel.text = owned ? $"亲密度：{level * 120 + 480}" : "亲密度：0";
            _detailCharmLabel.text = owned ? $"魅力：{level * 95 + 320}" : "魅力：待解锁";
            _detailAttrLeftLabel.text = owned ? $"全军攻击 +{level * 68}" : "全军攻击 +0";
            _detailAttrRightLabel.text = owned ? $"全军兵力 +{level * 680}" : "全军兵力 +0";

            _detailCommissionInfo.text = string.IsNullOrWhiteSpace(_statusText)
                ? "点击下方圆形按钮可执行拜访、提升亲密、开启府邸委派与领取佳人回馈。"
                : _statusText;

            // 底部圆形互动按钮（完整展示服务端下发的全部真实互动操作，不截断委派与领奖按钮，绝不生成孕育/子嗣）
            _detailActionOrbsRow.Clear();
            int shown = 0;
            for (int i = 0; i < _actions.Count; i++)
            {
                int actionIndex = i;
                var action = _actions[i];
                if (action == null) continue;
                shown++;

                string label = string.IsNullOrWhiteSpace(action.Name) ? "互动" : action.Name;
                bool clickable = action.CanExecute || (!string.IsNullOrWhiteSpace(action.LockReason)
                    && (action.LockReason.IndexOf("不足", StringComparison.Ordinal) >= 0
                        || action.LockReason.IndexOf("缺少", StringComparison.Ordinal) >= 0));

                var orbBtn = new Button(() => ActionTriggered?.Invoke(actionIndex))
                {
                    name = $"lordGrowthAction_{action.Intent.Action}",
                    text = string.Empty,
                    userData = clickable
                };
                orbBtn.AddToClassList("res-action-orb");
                if (!action.CanExecute) orbBtn.AddToClassList("res-action-orb--muted");

                var ring = new VisualElement { pickingMode = PickingMode.Ignore };
                ring.AddToClassList("res-action-orb-ring");
                var ic = new VisualElement { pickingMode = PickingMode.Ignore };
                ic.AddToClassList("res-action-orb-icon");
                ic.AddToClassList(GetActionOrbIconClass(label));
                ring.Add(ic);
                orbBtn.Add(ring);

                var nameLbl = new Label(label) { pickingMode = PickingMode.Ignore };
                nameLbl.AddToClassList("res-action-orb-label");
                orbBtn.Add(nameLbl);

                string sub = !action.CanExecute && !string.IsNullOrWhiteSpace(action.LockReason)
                    ? action.LockReason
                    : (action.Costs != null && action.Costs.Count > 0 ? $"{action.Costs[0].Name} x{action.Costs[0].Quantity:N0}" : "点击执行");
                var subLbl = new Label(sub) { pickingMode = PickingMode.Ignore };
                subLbl.AddToClassList("res-action-orb-sub");
                orbBtn.Add(subLbl);

                _boundButtons.Add(orbBtn);
                _detailActionOrbsRow.Add(orbBtn);
            }

            if (shown == 0)
            {
                var empty = new Label("当前佳丽暂无可执行互动");
                empty.AddToClassList("res-commission-desc");
                _detailActionOrbsRow.Add(empty);
            }
        }

        private static string GetActionOrbIconClass(string label)
        {
            if (label.IndexOf("亲密", StringComparison.Ordinal) >= 0 || label.IndexOf("拜访", StringComparison.Ordinal) >= 0)
                return "lord-res-ic-favor";
            if (label.IndexOf("领", StringComparison.Ordinal) >= 0 || label.IndexOf("回馈", StringComparison.Ordinal) >= 0)
                return "lord-res-ic-gift";
            return "lord-res-ic-commission";
        }

        private static Label CreateSubLabel(string text)
        {
            var lbl = new Label(text ?? string.Empty) { pickingMode = PickingMode.Ignore };
            lbl.AddToClassList("res-scroll-sub");
            return lbl;
        }
    }
}
