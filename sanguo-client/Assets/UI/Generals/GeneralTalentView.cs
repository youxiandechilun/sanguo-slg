using System;
using System.Collections.Generic;
using UnityEngine;
using UnityEngine.UIElements;

namespace Sanguo.UI
{
    public sealed class GeneralTalentNodeData
    {
        public string BranchKey;
        public int NodeIndex; // 1..5
        public int Level;
        public int MaxLevel;
        public bool Unlocked;
        public string BonusLabel;
        public string DetailText;
        public bool IsUltimate;
    }

    public sealed class GeneralTalentBranchState
    {
        public string SelectedBranch;
        public string BranchVerticalTitle;
        public int SelectedNodeIndex; // 1..5
        public IReadOnlyList<GeneralTalentNodeData> Nodes;
        public string PrimaryCostName;
        public long PrimaryCostNeed;
        public long PrimaryCostOwned;
        public long CopperCostNeed;
        public long CopperCostOwned;
        public bool HasOwnedCounts;
        public bool CanActivate;
        public string BlockReason;
        public string TotalBonusSummary;
    }

    /// <summary>
    /// 武将第二层「天赋」精工星图视图（参考图 5）：
    /// - 顶部破军/铁壁/奇谋分支切换 + 右侧竖排书法重天旗标；
    /// - 中央 Painter2D 绘制金色发光经脉连线 + 5 枚曲折排布圆形/终极方框天赋节点；
    /// - 底部凹槽展示天赋石与铜钱消耗 + 「激活」「属性加成」雕花按钮，道具不足点击直接提示「某某道具不足」。
    /// </summary>
    public sealed class GeneralTalentView : VisualElement
    {
        // 5 节点在星图画布中的归一化坐标 (参考图 5 的曲折星路路径)
        private static readonly Vector2[] NodeNormPositions =
        {
            new Vector2(0.16f, 0.22f),
            new Vector2(0.42f, 0.44f),
            new Vector2(0.68f, 0.24f),
            new Vector2(0.32f, 0.78f),
            new Vector2(0.72f, 0.74f)
        };

        private static readonly (string Key, string Label)[] Branches =
        {
            ("pojun", "破军"),
            ("tiebi", "铁壁"),
            ("qimou", "奇谋")
        };

        private readonly Dictionary<string, Button> _branchButtons = new Dictionary<string, Button>(3);
        private readonly VisualElement _canvasHost;
        private readonly TalentLinesElement _linesElement;
        private readonly VisualElement _nodesLayer;
        private readonly Label _verticalTitleLabel;
        private readonly Label _costPrimaryLabel;
        private readonly Label _costCopperLabel;
        private readonly Button _activateButton;
        private readonly Button _summaryButton;

        private GeneralTalentBranchState _state;
        private bool _pending;

        public event Action<string> BranchSelected;
        public event Action<string, int> NodeSelected;
        public event Action<string, int> ActivateRequested;
        public event Action<string> BlockedActionClicked;
        public event Action<string> SummaryClicked;

        public GeneralTalentView()
        {
            name = "generalTalentView";
            AddToClassList("gen-talent-root");

            // 顶部三分支切换
            var branchRow = new VisualElement();
            branchRow.AddToClassList("gen-talent-branch-row");
            foreach (var b in Branches)
            {
                string key = b.Key;
                var btn = new Button(() =>
                {
                    if (!_pending) BranchSelected?.Invoke(key);
                }) { name = $"talentBranch_{key}", text = b.Label };
                btn.AddToClassList("gen-talent-branch-btn");
                _branchButtons[key] = btn;
                branchRow.Add(btn);
            }
            Add(branchRow);

            // 中央星图画布
            _canvasHost = new VisualElement { name = "talentConstellationCanvas" };
            _canvasHost.AddToClassList("gen-talent-canvas");

            _linesElement = new TalentLinesElement();
            _linesElement.AddToClassList("gen-talent-lines");
            _linesElement.pickingMode = PickingMode.Ignore;
            _canvasHost.Add(_linesElement);

            _nodesLayer = new VisualElement();
            _nodesLayer.AddToClassList("gen-talent-nodes-layer");
            _nodesLayer.pickingMode = PickingMode.Ignore;
            _canvasHost.Add(_nodesLayer);

            var vertRibbon = new VisualElement { pickingMode = PickingMode.Ignore };
            vertRibbon.AddToClassList("gen-talent-vert-ribbon");
            _verticalTitleLabel = new Label("破\n军\n重\n天") { pickingMode = PickingMode.Ignore };
            _verticalTitleLabel.AddToClassList("gen-talent-vert-text");
            vertRibbon.Add(_verticalTitleLabel);
            _canvasHost.Add(vertRibbon);

            Add(_canvasHost);

            // 底部消耗与操作栏（仿图 5 底栏）
            var footer = new VisualElement();
            footer.AddToClassList("gen-talent-footer");

            var costLine = new VisualElement { pickingMode = PickingMode.Ignore };
            costLine.AddToClassList("gen-talent-cost-line");
            costLine.Add(new Label("消耗:") { pickingMode = PickingMode.Ignore }.WithClass("gen-talent-cost-title"));

            var matIc = new VisualElement { pickingMode = PickingMode.Ignore };
            matIc.AddToClassList("gen-talent-cost-ic");
            matIc.AddToClassList("gen-d2-ic-evo-next");
            costLine.Add(matIc);
            _costPrimaryLabel = new Label("0 / 0") { pickingMode = PickingMode.Ignore };
            _costPrimaryLabel.AddToClassList("gen-talent-cost-val");
            costLine.Add(_costPrimaryLabel);

            var copIc = new VisualElement { pickingMode = PickingMode.Ignore };
            copIc.AddToClassList("gen-talent-cost-ic");
            copIc.AddToClassList("gen-d2-ic-copper");
            costLine.Add(copIc);
            _costCopperLabel = new Label("0") { pickingMode = PickingMode.Ignore };
            _costCopperLabel.AddToClassList("gen-talent-cost-val");
            costLine.Add(_costCopperLabel);
            footer.Add(costLine);

            var btnRow = new VisualElement();
            btnRow.AddToClassList("gen-talent-btn-row");

            _activateButton = new Button(OnActivateClicked)
            {
                name = "heroGrowthActionUpgrade",
                text = "激活"
            };
            _activateButton.AddToClassList("gen-d2-gold-btn");
            _activateButton.AddToClassList("gen-talent-act-btn");
            btnRow.Add(_activateButton);

            _summaryButton = new Button(() =>
            {
                if (_state != null && !string.IsNullOrWhiteSpace(_state.TotalBonusSummary))
                    SummaryClicked?.Invoke(_state.TotalBonusSummary);
            }) { text = "属性加成" };
            _summaryButton.AddToClassList("gen-d2-bronze-btn");
            _summaryButton.AddToClassList("gen-talent-act-btn");
            btnRow.Add(_summaryButton);

            footer.Add(btnRow);
            Add(footer);
        }

        public void SetPending(bool pending)
        {
            _pending = pending;
            UpdateButtonStates();
        }

        public void Show(GeneralTalentBranchState state)
        {
            _state = state;
            if (state == null) return;

            foreach (var kv in _branchButtons)
            {
                bool active = string.Equals(kv.Key, state.SelectedBranch, StringComparison.Ordinal);
                kv.Value.EnableInClassList("gen-talent-branch-btn--active", active);
            }

            _verticalTitleLabel.text = string.IsNullOrWhiteSpace(state.BranchVerticalTitle)
                ? "一\n重\n天"
                : state.BranchVerticalTitle;

            _nodesLayer.Clear();
            int count = state.Nodes != null ? Math.Min(state.Nodes.Count, NodeNormPositions.Length) : 0;
            var activeFlags = new bool[count];
            for (int i = 0; i < count; i++)
            {
                var node = state.Nodes[i];
                activeFlags[i] = node.Level > 0;
                var pos = NodeNormPositions[i];

                var wrap = new VisualElement { pickingMode = PickingMode.Ignore };
                wrap.AddToClassList("gen-talent-node-wrap");
                wrap.style.left = Length.Percent(pos.x * 100f);
                wrap.style.top = Length.Percent(pos.y * 100f);

                var label = new Label($"{node.BonusLabel} ({node.Level}/{node.MaxLevel})") { pickingMode = PickingMode.Ignore };
                label.AddToClassList("gen-talent-node-label");
                if (node.Level > 0) label.AddToClassList("gen-talent-node-label--lit");
                wrap.Add(label);

                int capturedIdx = node.NodeIndex;
                string capturedBranch = node.BranchKey;
                var nodeBtn = new Button(() =>
                {
                    if (!_pending) NodeSelected?.Invoke(capturedBranch, capturedIdx);
                }) { name = $"talentNode_{capturedBranch}_{capturedIdx}" };
                nodeBtn.AddToClassList(node.IsUltimate ? "gen-talent-node-ult" : "gen-talent-node-orb");
                if (node.Level > 0) nodeBtn.AddToClassList("gen-talent-node--lit");
                if (!node.Unlocked) nodeBtn.AddToClassList("gen-talent-node--locked");
                if (node.NodeIndex == state.SelectedNodeIndex) nodeBtn.AddToClassList("gen-talent-node--selected");

                var ic = new VisualElement { pickingMode = PickingMode.Ignore };
                ic.AddToClassList("gen-talent-node-ic");
                ic.AddToClassList(GetNodeIconClass(i));
                nodeBtn.Add(ic);

                wrap.Add(nodeBtn);
                _nodesLayer.Add(wrap);
            }

            _linesElement.SetNodes(NodeNormPositions, activeFlags, count);

            // 底部消耗展示
            if (state.PrimaryCostNeed > 0)
            {
                string namePrefix = string.IsNullOrWhiteSpace(state.PrimaryCostName) ? "天赋石" : state.PrimaryCostName;
                _costPrimaryLabel.text = state.HasOwnedCounts
                    ? $"{namePrefix} {state.PrimaryCostOwned:N0}/{state.PrimaryCostNeed:N0}"
                    : $"{namePrefix} x{state.PrimaryCostNeed:N0}";
                bool lackPrimary = state.HasOwnedCounts && state.PrimaryCostOwned < state.PrimaryCostNeed;
                _costPrimaryLabel.EnableInClassList("gen-talent-cost--lack", lackPrimary);
            }
            else
            {
                _costPrimaryLabel.text = "已满级";
                _costPrimaryLabel.EnableInClassList("gen-talent-cost--lack", false);
            }

            if (state.CopperCostNeed > 0)
            {
                _costCopperLabel.text = $"{state.CopperCostNeed:N0}";
                bool lackCopper = state.HasOwnedCounts && state.CopperCostOwned < state.CopperCostNeed;
                _costCopperLabel.EnableInClassList("gen-talent-cost--lack", lackCopper);
            }
            else
            {
                _costCopperLabel.text = "0";
                _costCopperLabel.EnableInClassList("gen-talent-cost--lack", false);
            }

            _activateButton.text = state.PrimaryCostNeed <= 0 ? "已满级" : "激活";
            UpdateButtonStates();
        }

        private void UpdateButtonStates()
        {
            if (_state == null)
            {
                _activateButton.SetEnabled(false);
                return;
            }
            bool isShortage = !_state.CanActivate && IsResourceShortage(_state.BlockReason);
            bool clickable = !_pending && (_state.CanActivate || isShortage);
            _activateButton.SetEnabled(clickable);
            _summaryButton.SetEnabled(!_pending);
        }

        private void OnActivateClicked()
        {
            if (_pending || _state == null) return;
            if (!_state.CanActivate)
            {
                if (!string.IsNullOrWhiteSpace(_state.BlockReason))
                    BlockedActionClicked?.Invoke(_state.BlockReason);
                return;
            }
            ActivateRequested?.Invoke(_state.SelectedBranch, _state.SelectedNodeIndex);
        }

        private static bool IsResourceShortage(string reason) =>
            !string.IsNullOrWhiteSpace(reason)
            && (reason.IndexOf("不足", StringComparison.Ordinal) >= 0 || reason.IndexOf("缺少", StringComparison.Ordinal) >= 0);

        private static string GetNodeIconClass(int index) => index switch
        {
            0 => "gen-d2-ic-gear-weapon",
            1 => "gen-d2-ic-gear-armor",
            2 => "gen-d2-ic-skill1",
            3 => "gen-d2-ic-gear-helm",
            _ => "gen-d2-ic-skill2"
        };

        private sealed class TalentLinesElement : VisualElement
        {
            private Vector2[] _positions;
            private bool[] _lit;
            private int _count;

            public TalentLinesElement()
            {
                generateVisualContent += OnGenerateVisualContent;
            }

            public void SetNodes(Vector2[] positions, bool[] lit, int count)
            {
                _positions = positions;
                _lit = lit;
                _count = count;
                MarkDirtyRepaint();
            }

            private void OnGenerateVisualContent(MeshGenerationContext ctx)
            {
                if (_positions == null || _count < 2) return;
                float w = contentRect.width;
                float h = contentRect.height;
                if (w < 10f || h < 10f) return;

                var p = ctx.painter2D;
                p.lineCap = LineCap.Round;
                p.lineJoin = LineJoin.Round;

                for (int i = 0; i < _count - 1; i++)
                {
                    var a = new Vector2(_positions[i].x * w, _positions[i].y * h);
                    var b = new Vector2(_positions[i + 1].x * w, _positions[i + 1].y * h);
                    bool segmentLit = _lit != null && i < _lit.Length && _lit[i];

                    // 外发光底线
                    p.BeginPath();
                    p.MoveTo(a);
                    p.LineTo(b);
                    p.lineWidth = segmentLit ? 9f : 5f;
                    p.strokeColor = segmentLit ? new Color(0.95f, 0.74f, 0.24f, 0.34f) : new Color(0.28f, 0.22f, 0.16f, 0.55f);
                    p.Stroke();

                    // 内核心亮线
                    p.BeginPath();
                    p.MoveTo(a);
                    p.LineTo(b);
                    p.lineWidth = segmentLit ? 3.5f : 2f;
                    p.strokeColor = segmentLit ? new Color(1f, 0.88f, 0.48f, 0.96f) : new Color(0.56f, 0.46f, 0.32f, 0.78f);
                    p.Stroke();
                }
            }
        }
    }
}
