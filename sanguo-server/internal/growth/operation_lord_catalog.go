package growth

type opLordCatalog struct {
	Equipment struct {
		Slots []lordSlot
		Caps  struct {
			Enhance     int `json:"enhance_cap"`
			Refine      int `json:"refine_cap"`
			Gem         int `json:"gem_cap"`
			Inscription int `json:"inscription_cap"`
		} `json:"slot_stats"`
		Strength opLordCosts `json:"strengthening"`
		Refine   opLordCosts `json:"refinement"`
		Gem      struct {
			opLordCosts
			Open    int `json:"open_at_enhance"`
			Choices []choice
		}
		Inscription struct {
			opLordCosts
			Open    int `json:"open_at_refine"`
			Scripts []choice
		}
	}
	Banner struct {
		Level int `json:"unlock_account_level"`
		Start int `json:"initial_stars"`
		Cap   int `json:"max_stars"`
		Rows  []struct {
			Stars int
			Cost  map[string]int64
		} `json:"stages"`
	}
	Soul struct {
		Level      int              `json:"unlock_account_level"`
		Kind       string           `json:"accepted_item_kind"`
		Experience map[string]int64 `json:"xp_per_named_shard"`
		Reserve    struct {
			Shards []int64 `json:"protected_shards_by_current_star"`
		}
		Curve struct {
			Max  int
			Rows []struct {
				Level int
				Total int64 `json:"total_xp"`
			} `json:"levels"`
		} `json:"level_curve"`
	}
}

type opLordCosts struct {
	Rows []map[string]int64 `json:"cost_by_target"`
}

type opCollectionCatalog struct {
	Rules struct {
		Quantity int64 `json:"unlock_shards"`
		Start    int   `json:"unlock_level"`
		Cap      int   `json:"max_level"`
	}
	Collections map[string]struct {
		Asset   string  `json:"item_id"`
		Levels  []int64 `json:"level_costs"`
		Entries []struct {
			ID    string
			Shard string `json:"unlock_item_id"`
		}
	}
}

type opXPTable struct {
	Regular     []opXPThreshold
	Progression struct {
		Start int `json:"initial_rank"`
		Item  struct {
			ID string `json:"item_id"`
			XP int64  `json:"xp_each"`
		} `json:"xp_item"`
	}
	Special []struct{ ID string }
	Legacy  struct {
		ItemAlias map[string]string      `json:"item_alias"`
		Duplicate struct{ Grant opCost } `json:"duplicate_named_item"`
	}
}

type opXPThreshold struct {
	Rank       int
	Experience int64 `json:"total_exp"`
}

type opMountCatalog struct {
	Progress struct {
		Start     int              `json:"starting_rank"`
		From      int64            `json:"starting_xp"`
		Cap       int              `json:"max_rank"`
		Maximum   int64            `json:"max_total_xp"`
		Materials map[string]int64 `json:"materials_xp"`
		Advance   struct {
			Order  []string `json:"consume_order"`
			Change string   `json:"cap_change_item"`
		}
	} `json:"normal_progress"`
	Forms []struct {
		Rank       int
		Experience int64 `json:"total_xp"`
	} `json:"regular_forms"`
	Special []struct {
		ID     int
		Legacy string `json:"legacy_item_id"`
	} `json:"special_mounts"`
	Legacy struct {
		Gear struct {
			Slots []string `json:"slot_item_ids"`
		}
	}
}

type opAdvisorCatalog struct {
	Ownership struct {
		Legacy struct {
			IDs        []int
			UnlockRank int    `json:"legacy_unlock_rank"`
			Cost       opCost `json:"unlock_cost"`
			Duplicate  opCost `json:"new_distinct_duplicate_grant"`
		}
	}
	Acquisition struct {
		Route    string
		Timezone string `json:"time_zone"`
		Reset    string `json:"reset_local_time"`
		Free     int    `json:"free_visits_per_day"`
		Batches  []advisorBatch
	}
	Advisors []advisorOption
}

type opResidenceCatalog struct {
	Version     string
	Acquisition struct {
		Batches     []residenceBatch `json:"release_batches"`
		FreeVisits  int              `json:"daily_free_visits"`
		BonusVisits int              `json:"bonus_visits_per_day"`
		VisitShards int64            `json:"shards_per_visit"`
		Synthesis   struct {
			Shards  int64 `json:"required_shards"`
			Initial int   `json:"initial_affinity"`
		}
	}
	Characters  []residenceCharacter
	Commissions struct {
		Slots         int
		DailyStarts   int `json:"account_daily_starts"`
		StartAffinity int `json:"start_affinity"`
		Projects      map[string]residenceProject
	}
}
