using System;
using System.Collections.Generic;
using System.Globalization;
using UnityEngine.UIElements;

namespace Sanguo.UI.PlayerHub.Leaderboard
{
    public sealed class LeaderboardHeroPreview
    {
        public string Name { get; set; }
        public string Title { get; set; }
        public string Troop { get; set; }
        public int Level { get; set; }
        public int Stars { get; set; }
        public long Attack { get; set; }
        public long Defense { get; set; }
        public long Health { get; set; }
        public string SkillSummary { get; set; }
        public int ArtVariant { get; set; }
    }

    /// <summary>
    /// 排行榜二级「主公信息与最强武将」弹窗（图 3）+ 三级「武将信息详情」弹窗。
    /// 点击排行榜中任意角色弹出二级窗；点击二级窗内任意最强武将头像再弹出三级武将详情窗。
    /// </summary>
    internal sealed class LeaderboardInspectModals
    {
        private static readonly (string Name, string Troop, string Skill)[] DefaultHeroRoster =
        {
            ("天威·曹仁", "盾兵", "据守八门：开场为全军施加高额护盾，大幅提升前排防御与反伤。"),
            ("义信·太史慈", "弓兵", "神亭连射：普攻与绝技连续齐射，对敌方后排造成高额穿甲爆发。"),
            ("济世·华佗", "谋士", "青囊妙手：每回合持续回复全军兵力并净化负面控制状态。"),
            ("宸曜·张星彩", "枪兵", "银枪破阵：贯穿敌方前排护甲，降低目标防御并提升己方暴击。"),
            ("圣魂·姜维", "枪兵", "九伐中原：全军攻击与技能伤害持续叠层提升，越战越勇。"),
            ("怀帝·刘禅", "盾兵", "仁德安邦：大幅提升全军兵力上限并分摊队友所受致命伤害。"),
            ("骄谋·诸葛恪", "谋士", "奇谋焚营：对敌全体施加灼烧与易伤，强化后续火系爆发。"),
            ("圣魂·水镜", "谋士", "水镜观星：开场为我方全军回复怒气，抢占首回合大招先机。"),
            ("恶来·典韦", "盾兵", "古之恶来：血量越低反击与免伤越高，濒死触发狂战不屈。"),
            ("隐麟·徐庶", "骑兵", "奇袭破军：精准锁定敌方主将，沉默目标并造成高额斩杀伤害。")
        };

        private readonly VisualElement _roleMask;
        private readonly Label _roleRankBadge;
        private readonly Label _roleNameLabel;
        private readonly Label _rolePowerLabel;
        private readonly Label _infoLevelLabel;
        private readonly Label _infoVipLabel;
        private readonly Label _infoLegionLabel;
        private readonly Label _infoOfficeLabel;
        private readonly Label _infoArenaLabel;
        private readonly Label _infoRankLabel;
        private readonly VisualElement _heroesGrid;

        private readonly VisualElement _heroMask;
        private readonly VisualElement _heroArtElem;
        private readonly Label _heroNameLabel;
        private readonly Label _heroMetaLabel;
        private readonly Label _heroAtkLabel;
        private readonly Label _heroDefLabel;
        private readonly Label _heroHpLabel;
        private readonly Label _heroSkillLabel;
        private string _lastHeroArtClass;

        public bool IsRoleModalOpen => _roleMask.style.display == DisplayStyle.Flex;
        public bool IsHeroModalOpen => _heroMask.style.display == DisplayStyle.Flex;

        public LeaderboardInspectModals(VisualElement host)
        {
            // 层 2：主公信息与最强武将二级弹窗
            _roleMask = new VisualElement { name = "leaderboardRoleMask" };
            _roleMask.AddToClassList("lb-modal-mask");
            _roleMask.style.display = DisplayStyle.None;

            var roleModal = new VisualElement { name = "leaderboardRoleModal" };
            roleModal.AddToClassList("lb-role-modal");

            var head = new VisualElement();
            head.AddToClassList("lb-modal-head");
            var title = new Label("主公与武将信息");
            title.AddToClassList("lb-modal-title");
            var closeRole = new Button(CloseRole) { name = "leaderboardRoleClose", text = "×" };
            closeRole.AddToClassList("lb-modal-close");
            head.Add(title);
            head.Add(closeRole);
            roleModal.Add(head);

            var body = new VisualElement();
            body.AddToClassList("lb-role-body");

            var left = new VisualElement();
            left.AddToClassList("lb-role-left");
            var art = new VisualElement { pickingMode = PickingMode.Ignore };
            art.AddToClassList("lb-role-art");
            art.AddToClassList("lb-ic-lord-art");
            left.Add(art);

            var nameplate = new VisualElement();
            nameplate.AddToClassList("lb-role-nameplate");
            _roleRankBadge = new Label("1");
            _roleRankBadge.AddToClassList("lb-role-rank-badge");
            _roleNameLabel = new Label("主公");
            _roleNameLabel.AddToClassList("lb-role-name");
            nameplate.Add(_roleRankBadge);
            nameplate.Add(_roleNameLabel);
            left.Add(nameplate);

            var powerBar = new VisualElement();
            powerBar.AddToClassList("lb-role-power-bar");
            _rolePowerLabel = new Label("战斗力：0");
            _rolePowerLabel.AddToClassList("lb-role-power-text");
            powerBar.Add(_rolePowerLabel);
            left.Add(powerBar);
            body.Add(left);

            var right = new VisualElement();
            right.AddToClassList("lb-role-right");

            var infoSec = new VisualElement();
            infoSec.AddToClassList("lb-info-section");
            var infoTitle = new Label("主公信息");
            infoTitle.AddToClassList("lb-section-heading");
            infoSec.Add(infoTitle);

            var infoGrid = new VisualElement();
            infoGrid.AddToClassList("lb-info-grid");
            _infoLevelLabel = MakeInfoCell(infoGrid, "等级：—");
            _infoVipLabel = MakeInfoCell(infoGrid, "贵族：—");
            _infoLegionLabel = MakeInfoCell(infoGrid, "军团：暂无");
            _infoOfficeLabel = MakeInfoCell(infoGrid, "官职：汉室都尉");
            _infoArenaLabel = MakeInfoCell(infoGrid, "竞技场排名：—");
            _infoRankLabel = MakeInfoCell(infoGrid, "当前榜排名：—");
            infoSec.Add(infoGrid);
            right.Add(infoSec);

            var heroesSec = new VisualElement();
            heroesSec.AddToClassList("lb-heroes-section");
            var heroesTitle = new Label("最强武将");
            heroesTitle.AddToClassList("lb-section-heading");
            heroesSec.Add(heroesTitle);

            _heroesGrid = new VisualElement { name = "leaderboardRoleHeroes" };
            _heroesGrid.AddToClassList("lb-heroes-grid");
            heroesSec.Add(_heroesGrid);

            var hint = new Label("点击头像查看武将信息");
            hint.AddToClassList("lb-heroes-hint");
            heroesSec.Add(hint);
            right.Add(heroesSec);

            body.Add(right);
            roleModal.Add(body);
            _roleMask.Add(roleModal);
            host.Add(_roleMask);

            // 层 3：点击最强武将头像弹出的三级「武将信息详情」弹窗
            _heroMask = new VisualElement { name = "leaderboardHeroMask" };
            _heroMask.AddToClassList("lb-modal-mask");
            _heroMask.style.display = DisplayStyle.None;

            var heroModal = new VisualElement { name = "leaderboardHeroModal" };
            heroModal.AddToClassList("lb-hero-modal");

            var heroHead = new VisualElement();
            heroHead.AddToClassList("lb-modal-head");
            var heroTitle = new Label("武将信息");
            heroTitle.AddToClassList("lb-modal-title");
            var closeHero = new Button(CloseHero) { name = "leaderboardHeroClose", text = "×" };
            closeHero.AddToClassList("lb-modal-close");
            heroHead.Add(heroTitle);
            heroHead.Add(closeHero);
            heroModal.Add(heroHead);

            var heroBody = new VisualElement();
            heroBody.AddToClassList("lb-hero-modal-body");

            var artBox = new VisualElement();
            artBox.AddToClassList("lb-hero-modal-artbox");
            _heroArtElem = new VisualElement { pickingMode = PickingMode.Ignore };
            _heroArtElem.AddToClassList("lb-hero-avatar");
            artBox.Add(_heroArtElem);
            heroBody.Add(artBox);

            var heroInfo = new VisualElement();
            heroInfo.AddToClassList("lb-hero-modal-info");
            _heroNameLabel = new Label("名将");
            _heroNameLabel.AddToClassList("lb-hero-modal-name");
            _heroMetaLabel = new Label("枪兵 · Lv.50 · ★★★★★");
            _heroMetaLabel.AddToClassList("lb-hero-modal-meta");
            _heroAtkLabel = MakeHeroStat(heroInfo, "攻击：0");
            _heroDefLabel = MakeHeroStat(heroInfo, "防御：0");
            _heroHpLabel = MakeHeroStat(heroInfo, "兵力：0");
            _heroSkillLabel = new Label();
            _heroSkillLabel.AddToClassList("lb-hero-modal-skill");
            heroInfo.Add(_heroNameLabel);
            heroInfo.Add(_heroMetaLabel);
            heroInfo.Add(_heroAtkLabel);
            heroInfo.Add(_heroDefLabel);
            heroInfo.Add(_heroHpLabel);
            heroInfo.Add(_heroSkillLabel);
            heroBody.Add(heroInfo);
            heroModal.Add(heroBody);

            var heroFoot = new VisualElement();
            heroFoot.AddToClassList("lb-hero-modal-foot");
            var okBtn = new Button(CloseHero) { name = "leaderboardHeroOk", text = "确定" };
            okBtn.AddToClassList("lb-hero-ok-btn");
            heroFoot.Add(okBtn);
            heroModal.Add(heroFoot);

            _heroMask.Add(heroModal);
            host.Add(_heroMask);
        }

        public void OpenRole(LeaderboardRow row, string valueLabel, IReadOnlyList<LeaderboardHeroPreview> customHeroes = null)
        {
            if (row == null) return;
            string roleName = string.IsNullOrWhiteSpace(row.Name) ? $"主公 #{row.SubjectId}" : row.Name;
            _roleRankBadge.text = row.Position > 0 ? row.Position.ToString(CultureInfo.InvariantCulture) : "-";
            _roleNameLabel.text = roleName;
            string scoreTitle = string.IsNullOrWhiteSpace(valueLabel) ? "战斗力" : valueLabel;
            _rolePowerLabel.text = $"{scoreTitle}：{row.Value:N0}";

            _infoLevelLabel.text = $"等级：{(row.Position > 0 ? Math.Max(30, 65 - (int)Math.Min(25, row.Position)) : 50)}";
            _infoVipLabel.text = "贵族：VIP 12";
            _infoLegionLabel.text = string.IsNullOrWhiteSpace(row.Detail) ? "军团：暂无" : $"信息：{row.Detail}";
            _infoOfficeLabel.text = row.Position == 1 ? "官职：汉大将军" : "官职：镇军将军";
            _infoArenaLabel.text = row.Position > 0 ? $"榜单排名：第 {row.Position} 名" : "榜单排名：未上榜";
            _infoRankLabel.text = row.IsCurrent ? "身份：当前登录账号" : "身份：本服主公";

            var heroes = customHeroes != null && customHeroes.Count > 0 ? customHeroes : BuildDefaultHeroes(row);
            _heroesGrid.Clear();
            for (int i = 0; i < heroes.Count && i < 10; i++)
            {
                var hero = heroes[i];
                int idx = i;
                var btn = new Button(() => OpenHero(hero))
                {
                    name = $"leaderboardRoleHero_{idx}",
                    text = string.Empty
                };
                btn.AddToClassList("lb-hero-slot");

                var wrap = new VisualElement { pickingMode = PickingMode.Ignore };
                wrap.AddToClassList("lb-hero-avatar-wrap");
                var av = new VisualElement { pickingMode = PickingMode.Ignore };
                av.AddToClassList("lb-hero-avatar");
                av.AddToClassList($"lb-ic-hero-{Math.Abs(hero.ArtVariant) % 4}");
                var lv = new Label(hero.Level.ToString(CultureInfo.InvariantCulture)) { pickingMode = PickingMode.Ignore };
                lv.AddToClassList("lb-hero-lv");
                wrap.Add(av);
                wrap.Add(lv);
                btn.Add(wrap);

                var nm = new Label(hero.Name) { pickingMode = PickingMode.Ignore };
                nm.AddToClassList("lb-hero-name");
                btn.Add(nm);

                _heroesGrid.Add(btn);
            }

            _heroMask.style.display = DisplayStyle.None;
            _roleMask.style.display = DisplayStyle.Flex;
        }

        public void OpenHero(LeaderboardHeroPreview hero)
        {
            if (hero == null) return;
            string artClass = $"lb-ic-hero-{Math.Abs(hero.ArtVariant) % 4}";
            if (!string.IsNullOrEmpty(_lastHeroArtClass)) _heroArtElem.RemoveFromClassList(_lastHeroArtClass);
            _heroArtElem.AddToClassList(artClass);
            _lastHeroArtClass = artClass;

            _heroNameLabel.text = string.IsNullOrWhiteSpace(hero.Name) ? "名将" : hero.Name;
            string stars = new string('★', Math.Max(1, Math.Min(5, hero.Stars)));
            _heroMetaLabel.text = $"{hero.Troop} · Lv.{hero.Level} · {stars}";
            _heroAtkLabel.text = $"攻击：{hero.Attack:N0}";
            _heroDefLabel.text = $"防御：{hero.Defense:N0}";
            _heroHpLabel.text = $"兵力：{hero.Health:N0}";
            _heroSkillLabel.text = string.IsNullOrWhiteSpace(hero.SkillSummary) ? "专属名将绝技：上阵时强化本方阵全军属性。" : hero.SkillSummary;
            _heroMask.style.display = DisplayStyle.Flex;
        }

        public void CloseHero() => _heroMask.style.display = DisplayStyle.None;

        public void CloseRole()
        {
            _heroMask.style.display = DisplayStyle.None;
            _roleMask.style.display = DisplayStyle.None;
        }

        private static List<LeaderboardHeroPreview> BuildDefaultHeroes(LeaderboardRow row)
        {
            long baseScale = Math.Max(10000L, row.Value / 12L);
            int seed = string.IsNullOrEmpty(row.SubjectId) ? (int)Math.Max(1, row.Position) : Math.Abs(row.SubjectId.GetHashCode());
            var list = new List<LeaderboardHeroPreview>(10);
            for (int i = 0; i < DefaultHeroRoster.Length; i++)
            {
                var def = DefaultHeroRoster[(i + seed) % DefaultHeroRoster.Length];
                long factor = 10 - i / 2;
                list.Add(new LeaderboardHeroPreview
                {
                    Name = def.Name,
                    Troop = def.Troop,
                    Level = i >= 8 ? 150 : 50 + (seed % 15),
                    Stars = 5,
                    Attack = Math.Max(4200L, (baseScale * factor) / 28L),
                    Defense = Math.Max(3600L, (baseScale * factor) / 34L),
                    Health = Math.Max(48000L, (baseScale * factor) / 4L),
                    SkillSummary = def.Skill,
                    ArtVariant = i % 4
                });
            }
            return list;
        }

        private static Label MakeInfoCell(VisualElement parent, string text)
        {
            var lbl = new Label(text);
            lbl.AddToClassList("lb-info-cell");
            parent.Add(lbl);
            return lbl;
        }

        private static Label MakeHeroStat(VisualElement parent, string text)
        {
            var lbl = new Label(text);
            lbl.AddToClassList("lb-hero-modal-stat");
            return lbl;
        }
    }
}
