using System;
using System.Collections;
using System.IO;
using System.Linq;
using NUnit.Framework;
using Sanguo.UI;
using Sanguo.UI.PlayerHub.Inventory;
using UnityEngine;
using UnityEngine.TestTools;
using UnityEngine.UIElements;

namespace Sanguo.Tests.Integration
{
    public sealed partial class FormalLoginSmokeTests
    {
        [UnityTest]
        public IEnumerator MainCitySalvagesTheSelectedLegacyEquipmentInstance()
        {
            const string server = "http://127.0.0.1:18119";
            const string fixture = "SANGUO_EQUIPMENT_SALVAGE_FIXTURE";
            VisualElement root = null;
            yield return SignInPreparedRole(fixture, server, value => root = value);
            var input = JsonUtility.FromJson<SeasonFieldFixtureInput>(File.ReadAllText(Environment.GetEnvironmentVariable(fixture)));
            string instance = input.prepared.instance_id;
            var app = LoginSessionState.App;
            var before = app.Inventory.Store.Snapshot;
            long stone = before.QuantityOf("equip_stone");
            long iron = before.QuantityOf("refine_iron");
            long copper = before.QuantityOf("copper");

            yield return OpenPlayerHub(root, "btnBag", "府库行囊");
            yield return WaitUntil(() => IsUsable(root, "inventoryInstanceSalvageOpen"), "正式背包未开放实例熔炼入口");
            Click(root, "inventoryInstanceSalvageOpen");
            yield return WaitUntil(() => root.Q<Label>("playerHubTitle")?.text == "实例熔炼", "背包未进入实例熔炼面板");
            ListView list = null;
            yield return WaitUntil(() =>
            {
                list = root.Q<ListView>("inventoryInstanceSalvageList");
                return list?.itemsSource?.OfType<InventoryInstanceSalvageRow>().Any(row => row.InstanceId == instance) == true;
            }, "背包未从正式养成列表读到待熔炼实例");
            list.SetSelection(list.itemsSource.OfType<InventoryInstanceSalvageRow>().ToList().FindIndex(row => row.InstanceId == instance));
            yield return WaitUntil(() => IsUsable(root, "inventoryInstanceSalvageReview"), "正式实例未显示熔炼入口");
            Click(root, "inventoryInstanceSalvageReview");
            yield return WaitUntil(() => IsUsable(root, "inventoryInstanceSalvageConfirm"), "实例熔炼未显示二次确认");
            Assert.That(root.Q<Label>("inventoryInstanceSalvageInstanceId").text, Does.Contain(instance));
            Assert.That(app.Inventory.Store.Snapshot.QuantityOf("equip_stone"), Is.EqualTo(stone));
            Click(root, "inventoryInstanceSalvageConfirm");
            yield return WaitUntil(() => IsShown(root, "inventoryInstanceSalvageReceipt") &&
                app.Growth.Store.Snapshot.Items.All(item => item.Id != instance), "实例未从正式清单消失或缺少熔炼回执");

            var after = app.Inventory.Store.Snapshot;
            Assert.That(after.QuantityOf("equip_stone"), Is.EqualTo(stone + 15));
            Assert.That(after.QuantityOf("refine_iron"), Is.EqualTo(iron + 6));
            Assert.That(after.QuantityOf("copper"), Is.EqualTo(copper));

            yield return SignInPreparedRole(fixture, server, value => root = value);
            var restored = LoginSessionState.App.Inventory.Store.Snapshot;
            Assert.That(restored.QuantityOf("equip_stone"), Is.EqualTo(stone + 15));
            Assert.That(restored.QuantityOf("refine_iron"), Is.EqualTo(iron + 6));
        }
    }
}
