package cache

import (
	"fmt"
	"time"
)

// 严格对应架构规划中的 Redis 7 大必用业务 Key 规范

const (
	TTLShejiShield   = 30 * time.Minute // 社稷占城 30 分钟免战保护罩
	TTLTacticBreak   = 15 * time.Minute // 火攻/水淹/断粮道 15 分钟破防窗口
	TTLLockDefault   = 5 * time.Second  // 分布式防并发抢城/防连点锁
	TTLDefenseMirror = 24 * time.Hour   // 拍平后的玩家防守阵容镜像缓存
	TTLSessionToken  = 7 * 24 * time.Hour
)

// 1. 实时排行榜（ZSET）
func KeyRankShejiWeekly(serverID int32, weekKey string) string {
	return fmt.Sprintf("sg:%d:rank:sheji:%s", serverID, weekKey)
}

func KeyRankSandtable(serverID int32, seasonID int64) string {
	return fmt.Sprintf("sg:%d:rank:sandtable:%d", serverID, seasonID)
}

func KeyRankPower(serverID int32) string {
	return fmt.Sprintf("sg:%d:rank:power", serverID)
}

func KeyRankLegion(serverID int32) string {
	return fmt.Sprintf("sg:%d:rank:legion", serverID)
}

// 2. 防并发分布式锁（SET NX EX）
func KeyLockShejiCity(serverID, cityID int32) string {
	return fmt.Sprintf("sg:%d:lock:city:%d", serverID, cityID)
}

func KeyLockPlayerAction(serverID int32, playerID int64) string {
	return fmt.Sprintf("sg:%d:lock:player:%d", serverID, playerID)
}

// 3. 限时倒计时与破防标记（String + TTL）
func KeyCityShield(serverID, cityID int32) string {
	return fmt.Sprintf("sg:%d:shield:city:%d", serverID, cityID)
}

func KeyPlayerTacticDebuff(serverID int32, seasonID, playerID int64, tacticType string) string {
	return fmt.Sprintf("sg:%d:sand:%d:debuff:%d:%s", serverID, seasonID, playerID, tacticType)
}

// 4. 玩家战前拍平防守镜像（Hash/JSON）
func KeyDefenseMirror(serverID int32, playerID int64, mode string) string {
	return fmt.Sprintf("sg:%d:mirror:%s:%d", serverID, mode, playerID)
}

// 5. 社稷 100 座城实时状态总表（Hash）
func KeyShejiCityMap(serverID int32) string {
	return fmt.Sprintf("sg:%d:sheji:cities", serverID)
}

// 6. 3 天大逃杀临时热战局（Hash，赛季结束即清理）
func KeySandtableTiles(serverID int32, seasonID int64) string {
	return fmt.Sprintf("sg:%d:sand:%d:tiles", serverID, seasonID)
}

// 7. 聊天与跨进程实时推送（List / PubSub）
func KeyChatWorld(serverID int32) string {
	return fmt.Sprintf("sg:%d:chat:world", serverID)
}

func KeyPubSubAdminBroadcast(serverID int32) string {
	return fmt.Sprintf("sg:%d:pubsub:broadcast", serverID)
}
