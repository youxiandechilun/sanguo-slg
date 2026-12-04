using System.Collections.Generic;

namespace Sanguo.UI.PlayerHub.Legion
{
    public enum LegionAction
    {
        Create,
        Apply,
        Approve,
        Leave
    }

    public readonly struct LegionIntent
    {
        public LegionAction Action { get; }
        public string LegionId { get; }
        public string TargetRoleId { get; }
        public string Name { get; }
        public bool FreeJoin { get; }

        public LegionIntent(
            LegionAction action,
            string legionId = null,
            string targetRoleId = null,
            string name = null,
            bool freeJoin = false)
        {
            Action = action;
            LegionId = legionId;
            TargetRoleId = targetRoleId;
            Name = name;
            FreeJoin = freeJoin;
        }
    }

    public class LegionViewState
    {
        public IReadOnlyList<LegionDirectoryRow> Directory { get; set; }
        public LegionSummaryView Current { get; set; }
        public IReadOnlyList<LegionMemberView> Members { get; set; }
        public IReadOnlyList<LegionApplicationView> Applications { get; set; }
        public bool CanLoadMoreDirectory { get; set; }
        public bool CanCreate { get; set; }
        public bool CanLeave { get; set; }
        public string CreateCostText { get; set; }
        public string CreateLockReason { get; set; }
        public string PendingApplicationText { get; set; }
        public string LeaveLockReason { get; set; }
    }

    public class LegionDirectoryRow
    {
        public string Id { get; set; }
        public string Name { get; set; }
        public string PowerText { get; set; }
        public string OccupancyText { get; set; }
        public string AdmissionText { get; set; }
        public string ApplyActionLabel { get; set; }
        public string UnavailableReason { get; set; }
        public bool CanApply { get; set; }
    }

    public class LegionSummaryView
    {
        public string Id { get; set; }
        public string Name { get; set; }
        public string PowerText { get; set; }
        public string OccupancyText { get; set; }
        public string OfficeLabel { get; set; }
        public string Announcement { get; set; }
        public string AdmissionText { get; set; }
    }

    public class LegionMemberView
    {
        public string Id { get; set; }
        public string Name { get; set; }
        public string OfficeLabel { get; set; }
        public string PowerText { get; set; }
        public int Level { get; set; }
    }

    public class LegionApplicationView
    {
        public string Id { get; set; }
        public string Name { get; set; }
        public string TimeText { get; set; }
        public string UnavailableReason { get; set; }
        public bool CanApprove { get; set; }
    }
}
