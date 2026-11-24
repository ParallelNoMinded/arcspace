package api

import (
	"context"
	"testing"
)

func TestPostgresNormCatalogKeepsItemsAndScales(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE categories(id TEXT,name TEXT); CREATE TEMP TABLE difficulty_levels(id TEXT,name TEXT);
	CREATE TEMP TABLE normative_tasks(id TEXT,title TEXT,category_id TEXT,difficulty_level_id TEXT,base_hours FLOAT,dor TEXT,dod TEXT,risks_blockers TEXT,scale_description TEXT,support_hours_monthly FLOAT,sheet_name TEXT);
	CREATE TEMP TABLE task_dod_items(task_id TEXT,item_number INT,description TEXT);CREATE TEMP TABLE task_dor_items(task_id TEXT,item_number INT,description TEXT);
	CREATE TEMP TABLE task_scaling_coefficients(task_id TEXT,multiplier FLOAT,description TEXT,sort_order INT);
	INSERT INTO categories VALUES ('c','DS');INSERT INTO difficulty_levels VALUES ('d','Базовый');
	INSERT INTO normative_tasks VALUES ('TEST-N1','Тестовая работа','c','d',8,'готовы данные','пройдены проверки','','',0,'test');
	INSERT INTO task_dod_items VALUES ('TEST-N1',1,'проверено');INSERT INTO task_dor_items VALUES ('TEST-N1',1,'согласовано');
	INSERT INTO task_scaling_coefficients VALUES ('TEST-N1',1.5,'больше данных',1);`)
	if err != nil {
		t.Fatal(err)
	}
	tasks, err := fetchPostgresNormCatalog(ctx, tx)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("local catalog: %+v %v", tasks, err)
	}
	n := tasks[0]
	if n.Category != "DS" || n.BaseHours != 8 || len(n.DODItems) != 1 || len(n.DORItems) != 1 || len(n.ScalingCoefficients) != 1 || n.ScalingCoefficients[0].Multiplier != 1.5 {
		t.Fatalf("catalog lost estimate inputs: %+v", n)
	}
}
