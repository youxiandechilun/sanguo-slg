using System;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;
using Sanguo.Network;

namespace Sanguo.Domains.Growth
{
    internal static class GrowthApi
    {
        public static Task<GrowthStatus> StatusAsync(RoleOperationGate.Scope scope, int generalId, string instanceId) =>
            scope.PostAsync<GrowthStatus>("growth.status", new StatusRequest(generalId, string.IsNullOrEmpty(instanceId) ? null : instanceId));

        public static Task<GrowthItemPage> ItemsAsync(RoleOperationGate.Scope scope, long after) =>
            scope.PostAsync<GrowthItemPage>("growth.items", after == 0 ? (object)new { } : new ItemCursor(after));

        public static Task<GrowthReceipt> ApplyAsync(RoleOperationGate.Scope scope, string requestId, GrowthOperation op) =>
            scope.PostAsync<GrowthReceipt>("growth.apply", new ApplyRequest(requestId, op));

        public static Task<RebirthPreview> RebirthPreviewAsync(RoleOperationGate.Scope scope, int generalId) =>
            scope.PostAsync<RebirthPreview>("growth.rebirthPreview", new { general_id = generalId });

        public static Task<InheritancePreview> InheritancePreviewAsync(RoleOperationGate.Scope scope, int generalId, int targetId) =>
            scope.PostAsync<InheritancePreview>("growth.inheritancePreview", new { general_id = generalId, target_general_id = targetId });

        private sealed class StatusRequest
        {
            public StatusRequest(int generalId, string instanceId)
            {
                GeneralId = generalId;
                InstanceId = instanceId;
            }

            [JsonProperty("general_id", DefaultValueHandling = DefaultValueHandling.Ignore)]
            public int GeneralId { get; }

            [JsonProperty("instance_id", NullValueHandling = NullValueHandling.Ignore)]
            public string InstanceId { get; }
        }

        private sealed class ItemCursor
        {
            public ItemCursor(long after) => After = after;

            [JsonProperty("after_id"), JsonConverter(typeof(Int64StringConverter))]
            public long After { get; }
        }

        [JsonObject(MemberSerialization.OptIn)]
        private sealed class ApplyRequest
        {
            private readonly GrowthOperation _op;
            public ApplyRequest(string requestId, GrowthOperation op)
            {
                RequestId = requestId;
                _op = op;
            }

            [JsonProperty("request_id")]
            public string RequestId { get; }

            [JsonProperty("action")]
            public string Action => _op.Action switch
            {
                GrowthAction.VisitBonus => "visit_bonus",
                GrowthAction.CommissionStart => "commission_start",
                GrowthAction.CommissionClaim => "commission_claim",
                _ => _op.Action.ToString().ToLowerInvariant()
            };

            [JsonProperty("expected_version", DefaultValueHandling = DefaultValueHandling.Include)]
            public long ExpectedVersion => _op.ExpectedVersion;

            [JsonProperty("module_id", DefaultValueHandling = DefaultValueHandling.Ignore)]
            public int ModuleId => _op.ModuleId;

            [JsonProperty("general_id", DefaultValueHandling = DefaultValueHandling.Ignore)]
            public int GeneralId => _op.GeneralId;

            [JsonProperty("target_general_id", DefaultValueHandling = DefaultValueHandling.Ignore)]
            public int TargetGeneralId => _op.TargetGeneralId;

            [JsonProperty("target_rank", DefaultValueHandling = DefaultValueHandling.Ignore)]
            public int TargetRank => _op.TargetRank;

            [JsonProperty("count", DefaultValueHandling = DefaultValueHandling.Ignore)]
            public int Count => _op.Count;

            [JsonProperty("choice", DefaultValueHandling = DefaultValueHandling.Ignore)]
            public int Choice => _op.Choice;

            [JsonProperty("key", NullValueHandling = NullValueHandling.Ignore)]
            public string Key => OmitEmpty(_op.Key);

            [JsonProperty("slot", NullValueHandling = NullValueHandling.Ignore)]
            public string Slot => OmitEmpty(_op.Slot);

            [JsonProperty("item_id", NullValueHandling = NullValueHandling.Ignore)]
            public string ItemId => OmitEmpty(_op.ItemId);

            [JsonProperty("instance_id", NullValueHandling = NullValueHandling.Ignore)]
            public string InstanceId => OmitEmpty(_op.InstanceId);

            [JsonProperty("quote", NullValueHandling = NullValueHandling.Ignore)]
            public string Quote => OmitEmpty(_op.Quote);

            [JsonProperty("project_id", NullValueHandling = NullValueHandling.Ignore)]
            public string ProjectId => OmitEmpty(_op.ProjectId);

            [JsonProperty("ingredients", NullValueHandling = NullValueHandling.Ignore)]
            public System.Collections.Generic.IReadOnlyList<GrowthIngredient> Ingredients =>
                _op.Ingredients.Count == 0 ? null : _op.Ingredients;

            [JsonProperty("keep_slots", NullValueHandling = NullValueHandling.Ignore)]
            public System.Collections.Generic.IReadOnlyList<int> KeepSlots => _op.KeepSlots.Count == 0 ? null : _op.KeepSlots;

            private static string OmitEmpty(string value) => string.IsNullOrEmpty(value) ? null : value;
        }
    }
}
