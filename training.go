package main

// Stable keys link exercises to saved cards across backups and upgrades.
var trainingSamples = []sample{
	{Key: "spell-deadline", Title: "截止日期", Drill: "spelling", CardInput: CardInput{
		Category: "vocabulary", Prompt: "拼出表示「截止日期」的单词。The report is due tomorrow. Tomorrow is the ____.", Answer: "deadline", Reason: "meet a deadline 表示按期完成。",
	}},
	{Key: "spell-available", Title: "可用的", Drill: "spelling", CardInput: CardInput{
		Category: "vocabulary", Prompt: "拼出表示「可用的」的单词。The small meeting room is ____ from two until four.", Answer: "available", Reason: "available 作形容词，可以说 The room is available.",
	}},
	{Key: "spell-reliable", Title: "可靠的", Drill: "spelling", CardInput: CardInput{
		Category: "vocabulary", Prompt: "拼出表示「可靠的」的单词。We need a ____ backup that works every time.", Answer: "reliable", Reason: "rely 变为 reliable 时，y 变为 i。",
	}},
	{Key: "spell-accommodation", Title: "住宿", Drill: "spelling", CardInput: CardInput{
		Category: "vocabulary", Prompt: "拼出表示「住宿」的单词。Students can book ____ near the campus.", Answer: "accommodation", Reason: "accommodation 里有两组双写：cc 和 mm。",
	}},
	{Key: "spell-commute", Title: "通勤", Drill: "spelling", CardInput: CardInput{
		Category: "vocabulary", Prompt: "拼出表示「通勤」的单词。I ____ to the office by train every morning.", Answer: "commute", Reason: "commute 在这里是动词，也可以说 my daily commute。",
	}},
	{Key: "spell-evidence", Title: "证据", Drill: "spelling", CardInput: CardInput{
		Category: "vocabulary", Prompt: "拼出表示「证据」的单词。We need more ____ before we can explain the outage.", Answer: "evidence", Reason: "evidence 通常作不可数名词，用 more evidence。",
	}},
	{Key: "spell-maintenance", Title: "维护", Drill: "spelling", CardInput: CardInput{
		Category: "vocabulary", Prompt: "拼出表示「维护」的单词。The website will be offline for scheduled ____.", Answer: "maintenance", Reason: "动词是 maintain，名词是 maintenance，注意中间的 e。",
	}},
	{Key: "spell-temporary", Title: "临时的", Drill: "spelling", CardInput: CardInput{
		Category: "vocabulary", Prompt: "拼出表示「临时的」的单词。The team has found a ____ solution while we work on a permanent fix.", Answer: "temporary", Reason: "temporary 和 permanent 意思相对。",
	}},
	{Key: "spell-efficient", Title: "高效的", Drill: "spelling", CardInput: CardInput{
		Category: "vocabulary", Prompt: "拼出表示「高效的」的单词。The new process uses less time and energy. It is more ____.", Answer: "efficient", Reason: "efficient 表达节省时间或资源，注意两个 f。",
	}},
	{Key: "spell-priority", Title: "优先事项", Drill: "spelling", CardInput: CardInput{
		Category: "vocabulary", Prompt: "拼出表示「优先事项」的单词。Restoring service is our first ____.", Answer: "priority", Reason: "可以用 top priority 表示最重要的事项。",
	}},
	{Key: "spell-schedule", Title: "日程表", Drill: "spelling", CardInput: CardInput{
		Category: "vocabulary", Prompt: "拼出表示「日程表」的单词。Check the train ____ to find the last departure.", Answer: "schedule", Reason: "schedule 既能表示日程表，也能作动词表示安排。",
	}},
	{Key: "spell-recommend", Title: "推荐", Drill: "spelling", CardInput: CardInput{
		Category: "vocabulary", Prompt: "拼出表示「推荐」的单词。Can you ____ a quiet place to study?", Answer: "recommend", Reason: "recommend 中有一个 c、两个 m。",
	}},
	{Key: "dict-last-train", Title: "末班车时间", Drill: "dictation", CardInput: CardInput{
		Category: "listening", Prompt: "默写整句 · 末班车时间", Answer: "The last train leaves the station at half past nine.", AudioText: "The last train leaves the station at half past nine.", Reason: "留意 leaves 的词尾和 half past nine 的顺序。",
	}},
	{Key: "dict-desk", Title: "接待处留言", Drill: "dictation", CardInput: CardInput{
		Category: "listening", Prompt: "默写整句 · 接待处留言", Answer: "Please leave your phone number at the front desk.", AudioText: "Please leave your phone number at the front desk.", Reason: "front desk 指接待处，at 用来说明地点。",
	}},
	{Key: "dict-service", Title: "服务恢复", Drill: "dictation", CardInput: CardInput{
		Category: "listening", Prompt: "默写整句 · 服务恢复", Answer: "The service is back online after a short delay.", AudioText: "The service is back online after a short delay.", Reason: "back online 表示恢复在线，注意 a short delay 中的冠词。",
	}},
	{Key: "dict-meeting", Title: "会议改期", Drill: "dictation", CardInput: CardInput{
		Category: "listening", Prompt: "默写整句 · 会议改期", Answer: "We moved the meeting to Friday because the room was full.", AudioText: "We moved the meeting to Friday because the room was full.", Reason: "move the meeting to Friday 表示把会议改到周五。",
	}},
	{Key: "dict-loan", Title: "图书续借", Drill: "dictation", CardInput: CardInput{
		Category: "listening", Prompt: "默写整句 · 图书续借", Answer: "You can renew the book online before it is due.", AudioText: "You can renew the book online before it is due.", Reason: "renew the book 是续借，due 是到期。",
	}},
	{Key: "dict-backup", Title: "备份检查", Drill: "dictation", CardInput: CardInput{
		Category: "listening", Prompt: "默写整句 · 备份检查", Answer: "Please check the backup before you restart the server.", AudioText: "Please check the backup before you restart the server.", Reason: "before 引出从句，注意两处 the。",
	}},
	{Key: "write-introduction", Title: "写一段自我介绍", Drill: "composition", GoalWords: 30, CardInput: CardInput{
		Category: "writing", Prompt: "给第一次见面的同学写一段自我介绍。交代你的工作、为什么学英语，以及一个具体目标。", Answer: "I work in IT and look after servers for a small team. I am learning English so I can explain technical problems more clearly. This month I want to write one short update in English every Friday.", Reason: "有没有交代身份？学英语的原因和具体目标各是哪一句？",
	}},
	{Key: "write-message", Title: "给同事写一封改期邮件", Drill: "composition", GoalWords: 40, CardInput: CardInput{
		Category: "writing", Prompt: "你原定周三与同事开会，现在需要改期。说明原因、提出新时间，并请对方确认。", Answer: "Hi Alex, could we move our meeting from Wednesday morning to Thursday afternoon? I need to help the support team on Wednesday. I am free after two on Thursday. Please let me know if that works for you. Thanks for being flexible.", Reason: "原时间和新时间是否清楚？结尾有没有让对方容易回复的问题？",
	}},
	{Key: "write-opinion", Title: "写一段有例子的观点", Drill: "composition", GoalWords: 60, CardInput: CardInput{
		Category: "writing", Prompt: "有人喜欢独自学习，有人喜欢结伴学习。选一方，给出理由，并用一次具体经历支撑它。", Answer: "I prefer studying with a partner when I am learning a new skill. A partner can notice gaps that I miss on my own. Last week I explained a network problem to a colleague in English. She asked why the service stopped, and I realised I had skipped an important step. Her question helped me give a much clearer explanation the next day.", Reason: "开头是否直接表达立场？例子中的细节怎样支持你的理由？",
	}},
	{Key: "write-incident", Title: "写一则英文服务恢复通知", Drill: "composition", GoalWords: 40, CardInput: CardInput{
		Category: "writing", Prompt: "面向使用者写一则简短通知。说明哪个服务受影响、当前状态，以及仍然遇到问题时该怎么办。", Answer: "The file service is available again. Some users could not upload documents this morning while we repaired a storage issue. You can now try your upload again. If it still fails, please contact the support team with the time of the error and the file name.", Reason: "普通用户能否看懂影响？最后有没有具体可执行的下一步？",
	}},
}
