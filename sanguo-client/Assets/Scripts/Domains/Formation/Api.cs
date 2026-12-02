using System;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Sanguo.Domains.Shared;

namespace Sanguo.Domains.Formation
{
    internal static class FormationApi
    {
        public static Task<FormationPreset[]> ListAsync(RoleOperationGate.Scope scope) =>
            scope.PostAsync<FormationPreset[]>("formation.list", new { });

        public static Task<OwnedGeneral[]> OwnedAsync(RoleOperationGate.Scope scope) =>
            scope.PostAsync<OwnedGeneral[]>("formation.owned", new { });

        public static Task<WriteResult> SaveAsync(RoleOperationGate.Scope scope, string requestId, string mode,
            long version, FormationDraft draft) =>
            scope.PostAsync<WriteResult>("formation.save", new { request_id = requestId, mode, version, draft });

        public static Task<WriteResult> PublishDefenseAsync(RoleOperationGate.Scope scope, string requestId, long version) =>
            scope.PostAsync<WriteResult>("formation.defense.publish", new { request_id = requestId, version });

        public static Task<DefenseSnapshot> GetDefenseAsync(RoleOperationGate.Scope scope) =>
            scope.PostAsync<DefenseSnapshot>("formation.defense.get", new { });

        internal static string Name(FormationMode mode) => mode switch
        {
            FormationMode.Pve => "pve",
            FormationMode.Arena => "arena",
            FormationMode.Sheji => "sheji",
            FormationMode.Sandtable => "sandtable",
            FormationMode.Imperial => "imperial",
            _ => throw new ArgumentOutOfRangeException(nameof(mode))
        };

        [JsonObject(MemberSerialization.OptIn)]
        internal sealed class WriteResult
        {
            [JsonProperty("version")]
            public long Version { get; private set; }
        }
    }
}
