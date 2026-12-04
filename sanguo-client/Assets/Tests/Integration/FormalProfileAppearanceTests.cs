using System.Collections;
using System.Linq;
using NUnit.Framework;
using Sanguo.UI;
using UnityEngine.TestTools;
using UnityEngine.UIElements;

namespace Sanguo.Tests.Integration
{
    public sealed partial class FormalLoginSmokeTests
    {
        [UnityTest]
        public IEnumerator ProfileAppearanceKeepsFrameAndTitleAcrossFormalLogin()
        {
            const string server = "http://127.0.0.1:18090";
            const string fixture = "SANGUO_PROFILE_APPEARANCE_FIXTURE";
            VisualElement root = null;
            yield return SignInPreparedRole(fixture, server, value => root = value);
            var account = LoginSessionState.App.Account;
            var initial = account.GetAppearanceAsync();
            yield return WaitUntil(() => initial.IsCompleted, "没有收到正式外观配置");
            Assert.That(initial.Result.FrameId, Is.EqualTo("bronze"));
            Assert.That(initial.Result.TitleId, Is.Null.Or.Empty);
            Assert.That(root.Q<VisualElement>("portraitFrame").ClassListContains("profile-frame--bronze"), Is.True);
            string expectedTitle = initial.Result.Titles.Single(option => option.Id == "office_001").Name;
            var usedAvatar = account.Store.Snapshot.Status.Avatar;
            yield return OpenPlayerHub(root, "portraitWrap", "档案与设置");
            yield return WaitUntil(() => IsUsable(root, "profileAppearanceButton"), "档案未开放个人外观");
            Click(root, "profileAppearanceButton");
            yield return WaitUntil(() => IsUsable(root, "profileAppearanceOptioncampaign"), "第 80 关解锁的头像框未显示");
            Click(root, "profileAppearanceOptioncampaign");
            Click(root, "profileAppearanceApply");
            yield return WaitUntil(() => IsUsable(root, "profileAppearanceTitles"), "已提交头像框未刷新");
            Click(root, "profileAppearanceTitles");
            yield return WaitUntil(() => IsUsable(root, "profileAppearanceOptionoffice_001"), "正式官爵称号未显示");
            Click(root, "profileAppearanceOptionoffice_001");
            Click(root, "profileAppearanceApply");
            yield return WaitUntil(() => IsUsable(root, "playerHubClose"), "展示称号提交未结束");
            Click(root, "playerHubClose");
            yield return WaitUntil(() => root.Q<Label>("profileAppearanceSummary")?.text.Contains("亭长") == true,
                "返回档案未显示恢复后的正式称号");
            Assert.That(root.Q<VisualElement>("portraitFrame").ClassListContains("profile-frame--campaign"), Is.True);
            Assert.That(root.Q<Label>("lordTitleLabel").text, Is.EqualTo(expectedTitle));

            yield return SignInPreparedRole(fixture, server, value => root = value);
            account = LoginSessionState.App.Account;
            Assert.That(account.Store.Snapshot.Status.Avatar, Is.EqualTo(usedAvatar));
            var restored = account.GetAppearanceAsync();
            yield return WaitUntil(() => restored.IsCompleted, "重登后的正式外观请求未完成");
            Assert.That(restored.Result.FrameId, Is.EqualTo("campaign"));
            Assert.That(restored.Result.TitleId, Is.EqualTo("office_001"));
            yield return WaitUntil(() => root.Q<VisualElement>("portraitFrame")?.ClassListContains("profile-frame--campaign") == true &&
                root.Q<Label>("lordTitleLabel")?.text == expectedTitle, "重登后主城未恢复正式头像框和称号");
            yield return OpenPlayerHub(root, "portraitWrap", "档案与设置");
            yield return WaitUntil(() => IsUsable(root, "profileAppearanceButton"), "重登后个人外观入口关闭");
            Click(root, "profileAppearanceButton");
            yield return WaitUntil(() => IsUsable(root, "profileAppearanceTitles"), "重登后的称号选项未显示");
            Click(root, "profileAppearanceTitles");
            Click(root, "profileAppearanceOption__clear_title__");
            Click(root, "profileAppearanceApply");
            yield return WaitUntil(() => IsUsable(root, "playerHubClose"), "隐藏展示称号请求未完成");
            var cleared = account.GetAppearanceAsync();
            yield return WaitUntil(() => cleared.IsCompleted, "隐藏后正式读回未完成");
            Assert.That(cleared.Result.FrameId, Is.EqualTo("campaign"));
            Assert.That(cleared.Result.TitleId, Is.Null.Or.Empty);
            Assert.That(root.Q<Label>("lordTitleLabel").text, Is.Empty);
        }
    }
}
