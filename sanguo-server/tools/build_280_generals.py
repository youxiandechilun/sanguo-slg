#!/usr/bin/env python3
"""将 configs/generals.json 在保留首批 72 名精雕武将的基础上，补齐至全量 280 名真实三国历史独立武将（魏/蜀/吴/群各70名）。"""

import json
from pathlib import Path

CONFIG_PATH = Path(__file__).resolve().parents[1] / "configs" / "generals.json"

TROOP_RATIO = {
    "spear":  (1.05, 1.02, 1.00, 140),
    "cav":    (0.95, 1.18, 0.85, 165),
    "archer": (0.85, 1.22, 0.80, 135),
    "shield": (1.30, 0.78, 1.35, 115),
}

QUALITY_META = {
    "white":  (1, "偏将", 6,  "偏将·", 0.35, 1.4,  "normal_recruit",   1.25, 1.55, False),
    "green":  (2, "校尉", 10, "校尉·", 0.65, 2.6,  "normal_recruit",   1.45, 1.80, False),
    "blue":   (3, "良将", 12, "骁锐·", 1.00, 4.5,  "normal_recruit",   1.70, 2.10, False),
    "purple": (4, "名将", 15, "破军·", 2.20, 11.0, "advanced_recruit", 1.95, 2.65, False),
    "red":    (5, "无双", 18, "无双·", 4.20, 24.0, "advanced_recruit", 2.15, 3.30, True),
}

# 每项格式: (显示名, 兵种, 是否特殊尊号, 被动名, 大招名, 专武名[仅红品])
EXTRA_ROSTER = {
    "wei": {
        "white": [  # 补 7 -> 共 9
            ("偏将·朱灵", "spear", False, "冀州旧部", "长矛刺阵", ""),
            ("偏将·路招", "shield", False, "护卫军阵", "举盾防矢", ""),
            ("偏将·韩浩", "shield", False, "屯田护粮", "铁壁合围", ""),
            ("偏将·史涣", "cav", False, "轻骑斥候", "奔袭突砍", ""),
            ("偏将·夏侯尚", "cav", False, "征南轻骑", "快马奔突", ""),
            ("偏将·牛金", "spear", False, "死战不退", "狂枪横扫", ""),
            ("偏将·吕虔", "archer", False, "佩刀督军", "箭雨齐发", ""),
        ],
        "green": [  # 补 9 -> 共 11
            ("校尉·文聘", "shield", False, "江夏铁卫", "盾墙推击", ""),
            ("校尉·臧霸", "spear", False, "泰山悍卒", "霸枪裂甲", ""),
            ("校尉·曹真", "cav", False, "虎豹统领", "重骑冲锋", ""),
            ("校尉·曹休", "cav", False, "千里驹阵", "奔雷斩击", ""),
            ("校尉·郝昭", "shield", False, "陈仓死守", "火油固城", ""),
            ("校尉·郭淮", "archer", False, "雍凉防线", "连弩伏射", ""),
            ("校尉·王双", "spear", False, "流星锤威", "重锤猛砸", ""),
            ("校尉·蔡瑁", "archer", False, "荆州水师", "水箭齐射", ""),
            ("校尉·张允", "shield", False, "楼船甲士", "舟阵防线", ""),
        ],
        "blue": [  # 补 13 -> 共 15
            ("骁锐·夏侯惇", "shield", False, "独目刚烈", "刚烈重斩", ""),
            ("骁锐·夏侯渊", "archer", False, "虎步关右", "疾风连矢", ""),
            ("骁锐·张辽", "cav", False, "雁门轻骑", "突骑快斩", ""),
            ("骁锐·徐晃", "spear", False, "周亚夫风", "大斧破阵", ""),
            ("骁锐·张郃", "spear", False, "河间枪法", "巧变突刺", ""),
            ("骁锐·许褚", "shield", False, "虎卫力士", "巨锤震地", ""),
            ("骁锐·典韦", "shield", False, "双戟护主", "铁戟横扫", ""),
            ("骁锐·曹仁", "shield", False, "樊城铁盾", "金锁护阵", ""),
            ("骁锐·郭嘉", "archer", False, "鬼谋初显", "寒冰箭阵", ""),
            ("骁锐·司马懿", "archer", False, "隐忍谋算", "暗雷伏击", ""),
            ("骁锐·荀彧", "archer", False, "王佐之才", "驱虎吞狼", ""),
            ("骁锐·贾诩", "archer", False, "算无遗策", "乱武毒计", ""),
            ("虎痴卫士·许褚", "shield", True, "虎痴咆哮", "裂地猛击", ""),
        ],
        "purple": [  # 补 15 -> 共 17
            ("破军·夏侯渊", "archer", False, "三日五百", "奔雷神射", ""),
            ("破军·张辽", "cav", False, "合淝先锋", "破阵突骑", ""),
            ("破军·徐晃", "spear", False, "长驱破围", "宣花裂甲", ""),
            ("破军·张郃", "spear", False, "巧变用兵", "疾风枪阵", ""),
            ("破军·许褚", "shield", False, "裸衣狂战", "崩山重锤", ""),
            ("破军·典韦", "shield", False, "宛城血战", "双戟狂舞", ""),
            ("破军·曹仁", "shield", False, "八门固防", "铁壁回护", ""),
            ("破军·郭嘉", "archer", False, "遗计冰霜", "寒潮席卷", ""),
            ("破军·司马懿", "archer", False, "冢虎初醒", "鬼火雷鸣", ""),
            ("破军·荀彧", "archer", False, "节命辅政", "王佐天光", ""),
            ("破军·贾诩", "archer", False, "完杀毒谋", "帷幕暗袭", ""),
            ("破军·荀攸", "archer", False, "十二奇策", "奇谋破防", ""),
            ("破军·程昱", "archer", False, "十面埋伏", "伏兵烈箭", ""),
            ("破军·甄宓", "archer", False, "洛神轻舞", "凌波疗愈", ""),
            ("白门猛虎·张辽", "cav", True, "夺锐先声", "虎啸突斩", ""),
        ],
        "red": [  # 补 8 -> 共 12
            ("无双·夏侯渊", "archer", False, "虎步神射", "疾矢贯日", "虎步追风弓"),
            ("无双·夏侯惇", "shield", False, "刚烈反震", "啖睛狂斩", "麒麟断魂刀"),
            ("无双·荀彧", "archer", False, "王佐清风", "驱虎策阵", "尚书令印"),
            ("无双·荀攸", "archer", False, "百计奇谋", "十二绝策", "智囊玉简"),
            ("无双·贾诩", "archer", False, "乱武暗毒", "毒雾侵营", "黑羽毒扇"),
            ("无双·邓艾", "cav", False, "偷渡阴平", "奇兵斩关", "阴平铁戟"),
            ("无双·钟会", "archer", False, "权计连环", "剑阵纵横", "太傅玉剑"),
            ("无双·曹丕", "shield", False, "行殇继业", "放逐镇压", "魏王传玺"),
        ],
    },
    "shu": {
        "white": [
            ("偏将·简雍", "archer", False, "劝降说客", "连矢压制", ""),
            ("偏将·孙乾", "archer", False, "奔走传令", "援军齐射", ""),
            ("偏将·陈到", "spear", False, "白毦初阵", "护主长枪", ""),
            ("偏将·刘封", "cav", False, "上庸轻骑", "疾驰突斩", ""),
            ("偏将·孟达", "archer", False, "新城弓手", "暗箭突射", ""),
            ("偏将·张苞", "spear", False, "虎父犬子", "蛇矛猛刺", ""),
            ("偏将·关兴", "spear", False, "青龙后裔", "偃月快斩", ""),
        ],
        "green": [
            ("校尉·严颜", "shield", False, "断头将军", "巴郡铁盾", ""),
            ("校尉·马岱", "cav", False, "西凉伏骑", "斩首突袭", ""),
            ("校尉·王平", "shield", False, "街亭固阵", "无当盾阵", ""),
            ("校尉·张翼", "spear", False, "北伐宿将", "枪林突进", ""),
            ("校尉·张嶷", "spear", False, "荡寇铁枪", "破蛮连刺", ""),
            ("校尉·李严", "shield", False, "永安守备", "重盾护城", ""),
            ("校尉·吴懿", "cav", False, "益州重骑", "奔腾冲撞", ""),
            ("校尉·马良", "archer", False, "白眉智谋", "策论援射", ""),
            ("校尉·伊籍", "archer", False, "机辩护军", "清风箭雨", ""),
        ],
        "blue": [
            ("骁锐·刘备", "shield", False, "仁德聚众", "双股护阵", ""),
            ("骁锐·张飞", "spear", False, "燕人猛喝", "蛇矛裂阵", ""),
            ("骁锐·马超", "cav", False, "西凉快骑", "银枪奔袭", ""),
            ("骁锐·黄忠", "archer", False, "老将拉弓", "百步穿心", ""),
            ("骁锐·诸葛亮", "archer", False, "卧龙初出", "奇门箭雨", ""),
            ("骁锐·庞统", "archer", False, "凤雏巧计", "连环火矢", ""),
            ("骁锐·魏延", "spear", False, "嗜血狂骨", "奇袭斩击", ""),
            ("骁锐·姜维", "spear", False, "天水麒麟", "枪阵连刺", ""),
            ("骁锐·法正", "archer", False, "恩怨分明", "眩惑破防", ""),
            ("骁锐·徐庶", "archer", False, "举荐奇谋", "剑气箭阵", ""),
            ("骁锐·黄月英", "archer", False, "奇巧木牛", "机关连弩", ""),
            ("骁锐·关银屏", "spear", False, "虎女武魂", "青龙旋斩", ""),
            ("当阳喝断·张飞", "spear", True, "怒吼震敌", "断桥重击", ""),
        ],
        "purple": [
            ("破军·刘备", "shield", False, "昭烈仁心", "仁德护军", ""),
            ("破军·关羽", "spear", False, "武圣威严", "青龙劈斩", ""),
            ("破军·张飞", "spear", False, "万人敌势", "狂矛震慑", ""),
            ("破军·马超", "cav", False, "神威天将", "铁骑贯穿", ""),
            ("破军·黄忠", "archer", False, "定军神箭", "烈弓暴射", ""),
            ("破军·庞统", "archer", False, "连环妙算", "浴火轰击", ""),
            ("破军·魏延", "spear", False, "汉中猛将", "血刃狂斩", ""),
            ("破军·姜维", "spear", False, "继志北伐", "挑衅枪舞", ""),
            ("破军·法正", "archer", False, "奇策定蜀", "眩惑雷击", ""),
            ("破军·徐庶", "archer", False, "破阵剑谋", "诛害箭阵", ""),
            ("破军·黄月英", "archer", False, "八阵机关", "木牛炮击", ""),
            ("破军·马云禄", "cav", False, "凤魄轻骑", "疾风枪雨", ""),
            ("破军·关银屏", "spear", False, "血祭青龙", "龙女破阵", ""),
            ("千里独行·关羽", "spear", True, "过关斩将", "偃月绝杀", ""),
            ("定军百步·黄忠", "archer", True, "老当益壮", "百步穿杨", ""),
        ],
        "red": [
            ("无双·刘备", "shield", False, "昭烈皇恩", "仁德天佑", "雌雄双股剑"),
            ("无双·法正", "archer", False, "恩怨奇谋", "眩惑破甲", "翼侯羽扇"),
            ("无双·徐庶", "archer", False, "无言剑策", "诛害破阵", "元直青锋"),
            ("无双·黄月英", "archer", False, "木牛流马", "连弩机关雨", "玲珑机关匣"),
            ("无双·马谡", "archer", False, "兵法熟读", "心战箭雨", "参军兵卷"),
            ("无双·关平", "spear", False, "龙吟随刃", "青龙连击", "斩马青龙刀"),
            ("无双·星彩", "shield", False, "敬哀护卫", "枪盾守御", "煌羽银盾"),
            ("无双·张星彩", "spear", False, "蜀汉铁卫", "誓守破敌", "龙纹铁枪"),
        ],
    },
    "wu": {
        "white": [
            ("偏将·朱治", "shield", False, "吴郡旧臣", "盾阵护军", ""),
            ("偏将·吕范", "archer", False, "治军严明", "齐射压制", ""),
            ("偏将·全琮", "spear", False, "桂阳守将", "长矛突击", ""),
            ("偏将·贺齐", "cav", False, "锦甲精兵", "突骑冲刺", ""),
            ("偏将·徐盛", "shield", False, "疑城拒敌", "伪城盾防", ""),
            ("偏将·朱桓", "spear", False, "濡须勇战", "奋矛重击", ""),
            ("偏将·陈武", "cav", False, "庐江死士", "猛冲断阵", ""),
        ],
        "green": [
            ("校尉·韩当", "archer", False, "解烦弓手", "精准强弓", ""),
            ("校尉·潘璋", "cav", False, "江表追击", "疾刀袭杀", ""),
            ("校尉·董袭", "shield", False, "断缆勇士", "铁甲抗伤", ""),
            ("校尉·祖茂", "cav", False, "赤帻诱敌", "舍身突击", ""),
            ("校尉·陆抗", "archer", False, "西陵谋守", "箭阵镇守", ""),
            ("校尉·诸葛恪", "archer", False, "东兴奇兵", "谋略齐射", ""),
            ("校尉·张昭", "archer", False, "内政老臣", "安邦箭令", ""),
            ("校尉·顾雍", "shield", False, "江东丞相", "稳固防线", ""),
            ("校尉·虞翻", "archer", False, "纵玄谏策", "灵箭扰敌", ""),
        ],
        "blue": [
            ("骁锐·孙权", "shield", False, "碧眼统御", "江东铁盾", ""),
            ("骁锐·孙策", "cav", False, "激昂冲阵", "霸王初击", ""),
            ("骁锐·陆逊", "archer", False, "谦逊引火", "连营火箭", ""),
            ("骁锐·吕蒙", "spear", False, "克己蓄势", "渡江快枪", ""),
            ("骁锐·甘宁", "cav", False, "锦帆袭营", "奇袭双刀", ""),
            ("骁锐·太史慈", "archer", False, "天义连射", "双矢齐发", ""),
            ("骁锐·黄盖", "shield", False, "苦肉燃火", "火船突击", ""),
            ("骁锐·周泰", "shield", False, "不屈死战", "血盾硬抗", ""),
            ("骁锐·程普", "shield", False, "疠火老将", "铁矛护阵", ""),
            ("骁锐·鲁肃", "archer", False, "好施联盟", "榻上策射", ""),
            ("骁锐·孙尚香", "archer", False, "枭姬弯弓", "穿云连箭", ""),
            ("骁锐·小乔", "archer", False, "天香轻语", "红颜清风", ""),
            ("猛虎江东·孙坚", "spear", True, "英魂猛进", "古锭重斩", ""),
        ],
        "purple": [
            ("破军·孙权", "shield", False, "制衡调度", "东吴皇盾", ""),
            ("破军·孙策", "cav", False, "江东虎啸", "烈焰冲撞", ""),
            ("破军·陆逊", "archer", False, "书生拜将", "夷陵火矢", ""),
            ("破军·吕蒙", "spear", False, "士别三日", "暗袭断锋", ""),
            ("破军·甘宁", "cav", False, "百骑突营", "惊涛斩击", ""),
            ("破军·太史慈", "archer", False, "酣战神亭", "穿心双箭", ""),
            ("破军·黄盖", "shield", False, "诈降火攻", "赤焰冲阵", ""),
            ("破军·周泰", "shield", False, "十二创痕", "不屈血壁", ""),
            ("破军·程普", "shield", False, "三世宿将", "铁脊镇敌", ""),
            ("破军·鲁肃", "archer", False, "缔盟借势", "合纵连击", ""),
            ("破军·孙坚", "spear", False, "破虏威名", "猛虎劈岳", ""),
            ("破军·孙尚香", "archer", False, "弓腰姬射", "百花齐箭", ""),
            ("破军·小乔", "archer", False, "红颜火舞", "天香落焰", ""),
            ("破军·步练师", "archer", False, "安恤护军", "清露回春", ""),
            ("苦肉连环·黄盖", "shield", True, "赤壁苦肉", "焚船撞阵", ""),
        ],
        "red": [
            ("无双·周泰", "shield", False, "不屈血盾", "死战护主", "百创玄甲盾"),
            ("无双·鲁肃", "archer", False, "缔盟筹谋", "合纵箭雨", "榻上兵策"),
            ("无双·孙坚", "spear", False, "江东猛虎", "破虏重斩", "猛虎古锭刀"),
            ("无双·孙尚香", "archer", False, "枭姬神射", "流光连箭", "凤羽良弓"),
            ("无双·大乔", "archer", False, "国色流离", "江东灵风", "双乔玉扇"),
            ("无双·小乔", "archer", False, "天香弹伤", "赤焰红颜", "朱雀霓扇"),
            ("无双·凌统", "cav", False, "旋风突袭", "破阵双戟", "旋风双戟"),
            ("无双·徐盛", "shield", False, "破军疑城", "火城铁壁", "疑城重盾"),
        ],
    },
    "qun": {
        "white": [
            ("偏将·刘岱", "shield", False, "兖州守卒", "举盾防阵", ""),
            ("偏将·孔融", "archer", False, "北海文士", "礼乐箭雨", ""),
            ("偏将·韩馥", "shield", False, "冀州守备", "稳阵防御", ""),
            ("偏将·陶谦", "shield", False, "徐州安民", "守土护民", ""),
            ("偏将·张梁", "spear", False, "人公妖术", "黄巾乱刺", ""),
            ("偏将·张宝", "archer", False, "地公符咒", "雷符乱射", ""),
            ("偏将·波才", "cav", False, "黄巾悍匪", "流寇冲阵", ""),
        ],
        "green": [
            ("校尉·张绣", "cav", False, "北地枪王", "百鸟疾枪", ""),
            ("校尉·李傕", "spear", False, "西凉暴卒", "狂斧猛劈", ""),
            ("校尉·郭汜", "cav", False, "乱军掠阵", "铁蹄践踏", ""),
            ("校尉·张鲁", "archer", False, "五斗米道", "义舍符箭", ""),
            ("校尉·刘表", "shield", False, "荆州牧守", "自守铁盾", ""),
            ("校尉·马腾", "cav", False, "西凉铁骑", "奔马突击", ""),
            ("校尉·审配", "archer", False, "邺城死守", "强弩齐发", ""),
            ("校尉·田丰", "archer", False, "直言死谏", "奇策破敌", ""),
            ("校尉·沮授", "archer", False, "渐营谋略", "矢雨连击", ""),
        ],
        "blue": [
            ("骁锐·貂蝉", "archer", False, "闭月轻舞", "离间幻箭", ""),
            ("骁锐·董卓", "shield", False, "西凉暴虐", "重甲压境", ""),
            ("骁锐·张角", "archer", False, "太平雷道", "苍天落雷", ""),
            ("骁锐·华佗", "shield", False, "青囊初济", "回春妙手", ""),
            ("骁锐·左慈", "archer", False, "遁甲迷雾", "幻影飞矢", ""),
            ("骁锐·袁绍", "archer", False, "四世名门", "乱箭齐发", ""),
            ("骁锐·颜良", "cav", False, "双雄突锋", "烈马快刀", ""),
            ("骁锐·文丑", "spear", False, "河北猛枪", "铁枪横刺", ""),
            ("骁锐·公孙瓒", "cav", False, "白马从义", "轻骑奔射", ""),
            ("骁锐·陈宫", "archer", False, "明策智谋", "连环火矢", ""),
            ("骁锐·高顺", "shield", False, "陷阵铁军", "重盾突撞", ""),
            ("骁锐·袁术", "archer", False, "庸肆号令", "玉玺乱箭", ""),
            ("西凉铁骑·华雄", "spear", True, "汜水耀武", "耀武重刀", ""),
        ],
        "purple": [
            ("破军·貂蝉", "archer", False, "倾国魅影", "闭月连环", ""),
            ("破军·董卓", "shield", False, "酒池肉林", "暴虐镇压", ""),
            ("破军·张角", "archer", False, "黄天雷法", "九雷轰击", ""),
            ("破军·华佗", "shield", False, "急救青囊", "济世神疗", ""),
            ("破军·左慈", "archer", False, "化身遁甲", "太清幻阵", ""),
            ("破军·袁绍", "archer", False, "盟主齐射", "万箭覆盖", ""),
            ("破军·颜良", "cav", False, "河北骁勇", "断首重刀", ""),
            ("破军·文丑", "spear", False, "磐河铁骑", "狂枪横扫", ""),
            ("破军·公孙瓒", "cav", False, "义从奔袭", "白马连击", ""),
            ("破军·陈宫", "archer", False, "智迟明策", "谋士奇袭", ""),
            ("破军·高顺", "shield", False, "陷阵无双", "禁酒铁壁", ""),
            ("破军·华雄", "spear", False, "汜水斩将", "霸刀裂地", ""),
            ("破军·袁术", "archer", False, "伪帝号令", "妄尊箭阵", ""),
            ("破军·祝融", "cav", False, "火神后裔", "烈刃飞标", ""),
            ("南蛮象王·孟获", "shield", True, "七擒再起", "巨象踏阵", ""),
        ],
        "red": [
            ("无双·公孙瓒", "cav", False, "白马义从", "疾骑破阵", "白马长枪"),
            ("无双·高顺", "shield", False, "陷阵铁壁", "陷阵冲锋", "陷阵重盾"),
            ("无双·陈宫", "archer", False, "明策奇谋", "智迟连环", "明策竹简"),
            ("无双·华雄", "spear", False, "汜水霸斩", "狂刀破甲", "汜水大刀"),
            ("无双·袁术", "archer", False, "玉玺妄尊", "伪帝箭雨", "仲家伪玺"),
            ("无双·孟获", "shield", False, "南蛮再起", "蛮王践踏", "蛮王象牙锤"),
            ("无双·祝融", "cav", False, "烈火巨象", "火刃旋斩", "火神飞刀"),
            ("无双·于吉", "archer", False, "蛊惑幻雾", "太平邪咒", "太平清领杖"),
        ],
    },
}

FACTION_CODE = {"wei": 1, "shu": 2, "wu": 3, "qun": 4}


def main() -> None:
    existing = json.loads(CONFIG_PATH.read_text(encoding="utf-8"))
    by_id = {g["id"]: g for g in existing}
    used_names = {g["name"] for g in existing}
    if len(by_id) != len(existing) or len(used_names) != len(existing):
        raise ValueError("武将底表存在重复 ID 或重名")
    final_group_size = {"white": 9, "green": 11, "blue": 15, "purple": 17, "red": 12}

    added = []
    for faction, qdict in EXTRA_ROSTER.items():
        fc = FACTION_CODE[faction]
        for quality, items in qdict.items():
            qdigit, qlabel, apt, prefix, bmul, cmul, chan, ur1, urm, has_wpn = QUALITY_META[quality]
            first_extra = final_group_size[quality] - len(items) + 1
            for seq, (name, troop, is_spec, passive, ult, wpn) in enumerate(items, first_extra):
                gid = qdigit * 1000 + fc * 100 + seq
                if gid in by_id:
                    if by_id[gid]["name"] != name:
                        raise ValueError(f"武将 ID {gid} 已分配给 {by_id[gid]['name']}")
                    continue
                if name in used_names:
                    raise ValueError(f"Duplicate general name {name}")
                used_names.add(name)

                hp_r, atk_r, def_r, spd_base = TROOP_RATIO[troop]
                added.append({
                    "id": gid,
                    "name": name,
                    "faction": faction,
                    "quality": quality,
                    "quality_label": qlabel,
                    "aptitude": apt,
                    "prefix": "特殊尊号" if is_spec else prefix,
                    "is_special_name": is_spec,
                    "can_upgrade_quality": False,
                    "obtain_channel": chan,
                    "troop": troop,
                    "max_level": 200,
                    "max_cultivation": 15,
                    "base_quality_mul": bmul,
                    "max_cultivation_mul": cmul,
                    "base_hp": int(round(2000 * bmul * hp_r)),
                    "base_atk": int(round(400 * bmul * atk_r)),
                    "base_def": int(round(200 * bmul * def_r)),
                    "base_spd": int(spd_base + (qdigit - 3) * 6),
                    "passive_name": passive,
                    "ult_name": ult,
                    "ult_ratio_lv1": ur1,
                    "ult_ratio_max": urm,
                    "weapon_name": wpn if has_wpn else "",
                })

    full = sorted(existing + added, key=lambda x: x["id"])
    if len(full) != 280:
        raise ValueError(f"Expected 280 generals, got {len(full)}")
    if not added:
        print(f"[OK] Verified {len(full)} existing generals; no changes")
        return
    CONFIG_PATH.write_text(json.dumps(full, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"[OK] Generated full roster: {len(full)} unique Three Kingdoms generals -> {CONFIG_PATH}")


if __name__ == "__main__":
    main()
