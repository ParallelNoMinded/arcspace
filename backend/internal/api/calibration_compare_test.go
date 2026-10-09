package api

import (
	"strings"
	"testing"
)

const dolyaCSV = "\xef\xbb\xbfwbs_code,level,project_name,phase_name,epic_name,story_name,task_name,role,hours,risk_multiplier,dependency,start_date,end_date\n" +
	"1.1.1.1,4,Портал V2,MVP,Заявки,Создание заявки,Разработать API создания заявки,Backend Developer,6,1,,,\n" +
	"1.1.1.2,4,Портал V2,MVP,Заявки,Создание заявки,Форма создания заявки,Frontend Developer,4,1,,,\n" +
	"1.1.1.3,4,Портал V2,MVP,Заявки,Создание заявки,Проверить создание заявки,QA Engineer,2,1,,,\n" +
	"1.1.2.1,4,Портал V2,MVP,Заявки,Статус заявки,Показать статус заявки клиенту,Frontend Developer,\"1,5\",1,,,\n" +
	"1.1.2,3,Портал V2,MVP,Заявки,Статус заявки,,,,,,,\n"

func TestParseDolyaCSV(t *testing.T) {
	tasks, project, err := parseDolyaCSV(strings.NewReader(dolyaCSV))
	if err != nil {
		t.Fatal(err)
	}
	if project != "Портал V2" || len(tasks) != 4 {
		t.Fatalf("project=%q tasks=%d", project, len(tasks))
	}
	if tasks[3].Hours != 1.5 || tasks[0].Role != "Backend Developer" || tasks[0].Story != "Создание заявки" {
		t.Errorf("tasks: %+v", tasks)
	}
	semi := strings.ReplaceAll(strings.ReplaceAll(dolyaCSV, ",", ";"), "\"1;5\"", "1,5")
	if tasks, _, err := parseDolyaCSV(strings.NewReader(semi)); err != nil || len(tasks) != 4 || tasks[3].Hours != 1.5 {
		t.Errorf("semicolon CSV: %v %+v", err, tasks)
	}
	if _, _, err := parseDolyaCSV(strings.NewReader("a,b\n1,2\n")); err == nil || !strings.Contains(err.Error(), "story_name") {
		t.Errorf("missing columns must be reported: %v", err)
	}
}

func TestCompareWithExpert(t *testing.T) {
	expert, _, _ := parseDolyaCSV(strings.NewReader(dolyaCSV))
	resp := &AnalysisResponse{
		WBSEpics:   []WBSEpic{{ID: "E1", Name: "Заявки клиента"}},
		WBSStories: []WBSStory{{ID: "S1", EpicID: "E1", Name: "Создание заявки"}, {ID: "S2", EpicID: "E1", Name: "Уведомления по email"}},
		WBSTasks: []WBSTask{
			{ID: "TSK-1", StoryID: "S1", Name: "Разработать REST API создания заявки POST /requests", EstimatedHours: 12, RoleName: "Бэкенд-разработчик"},
			{ID: "TSK-2", StoryID: "S1", Name: "Разработать форму создания заявки на фронтенде", EstimatedHours: 8, RoleName: "Фронтенд-разработчик"},
			{ID: "TSK-3", StoryID: "S2", Name: "Отправка email-уведомлений", EstimatedHours: 6, RoleName: "Бэкенд-разработчик"},
			{ID: "AIT-1", StoryID: "S1", Name: "Сгенерировать API и форму", EstimatedHours: 3, Track: TrackAI},
		},
	}
	cmp := compareWithExpert(resp, TrackFull, expert)
	m := cmp.Metrics
	if m.ArcTasks != 3 || m.ExpertTasks != 4 || m.ArcHours != 26 || m.ExpertHours != 13.5 {
		t.Fatalf("metrics: %+v", m)
	}
	if m.MatchedStories != 1 || m.MatchedTasks != 2 {
		t.Fatalf("matched stories=%d tasks=%d pairs=%+v", m.MatchedStories, m.MatchedTasks, cmp.Pairs)
	}
	if m.DeltaPercent != 92.6 || m.PairMedianRatio != 2 {
		t.Errorf("delta=%v ratio=%v", m.DeltaPercent, m.PairMedianRatio)
	}
	addedNames := []string{}
	for _, a := range cmp.Added {
		addedNames = append(addedNames, a.Task)
	}
	got := strings.Join(addedNames, "|")
	if !strings.Contains(got, "Проверить создание заявки") || !strings.Contains(got, "Показать статус заявки клиенту") {
		t.Errorf("added: %v", addedNames)
	}
	if len(cmp.Removed) != 1 || cmp.Removed[0].Task != "Отправка email-уведомлений" {
		t.Errorf("removed: %+v", cmp.Removed)
	}
	var qa *CalibGroupStat
	for i := range cmp.ByRole {
		if cmp.ByRole[i].Name == "QA-инженер" {
			qa = &cmp.ByRole[i]
		}
	}
	if qa == nil || qa.ExpertTasks != 1 || qa.ArcTasks != 0 {
		t.Errorf("by role QA: %+v", cmp.ByRole)
	}
	if views := sideBySide(resp, TrackFull, expert, 10); len(views) != 2 || len(views[0].ArcTasks) != 2 || len(views[1].ArcTasks) != 0 {
		t.Errorf("side by side: %+v", views)
	}
}
