using System.Collections;
using System.Linq;
using NUnit.Framework;
using Sanguo.UI;
using Sanguo.UI.Generals.Archive;
using UnityEngine.TestTools;
using UnityEngine.UIElements;

namespace Sanguo.Tests.Integration
{
    public sealed partial class FormalLoginSmokeTests
    {
        [UnityTest]
        public IEnumerator MainCityArchiveLoadsTheEntireFormalCatalog()
        {
            VisualElement root = null;
            yield return SignInPreparedRole("SANGUO_FRIEND_SPAR_FIXTURE", "http://127.0.0.1:18115", value => root = value);
            var app = LoginSessionState.App;
            Click(root, "btnGenerals");
            yield return WaitUntil(() => IsUsable(root, "generalArchiveOpenButton"), "正式武将名册未显示图鉴入口");
            Click(root, "generalArchiveOpenButton");
            yield return WaitUntil(() => root.Q<ListView>("generalArchiveRows")?.itemsSource?.Count == 280,
                "正常主城入口没有打开正式图鉴目录");

            var list = root.Q<ListView>("generalArchiveRows");
            var all = list.itemsSource.Cast<GeneralArchiveRow>().ToArray();
            Assert.That(all.Select(row => row.Id), Is.EquivalentTo(app.Config.Generals.Keys));
            Assert.That(all.Count(row => row.IsOwned), Is.EqualTo(1));

            var search = root.Q<TextField>("generalArchiveSearch");
            search.value = "6406";
            yield return WaitUntil(() => list.itemsSource.Count == 1 &&
                root.Q<Label>("generalArchiveDetailOwned")?.text.Contains("未拥有") == true,
                "尚未拥有的武将未显示只读详情");
            Assert.That(root.Q<VisualElement>("generalArchiveDetail").Q<Button>(), Is.Null);

            search.value = "3401";
            yield return WaitUntil(() => list.itemsSource.Count == 1 &&
                root.Q<Label>("generalArchiveDetailOwned")?.text == "已拥有", "首招武将没有显示正式拥有状态");
            var portrait = root.Q<VisualElement>("generalArchiveDetailAvatar").style.backgroundImage.value.texture;
            Assert.That(portrait?.name, Is.EqualTo("avatar_3401"));
            Click(root, "playerHubClose");
            yield return WaitUntil(() => IsUsable(root, "generalArchiveOpenButton"), "关闭图鉴未返回正式名册");
        }
    }
}
