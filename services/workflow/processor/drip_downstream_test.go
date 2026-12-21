package workflow

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
	"github.com/texauhq/texau-v3-workflows/services/workflow/ratelimit"
)

func dripCol(id, typ string, parent string, deps ...string) *entities.TableColumn {
	c := &entities.TableColumn{ID: id, ColumnType: typ}
	if parent != "" {
		c.ParentColumnID = &parent
	}
	if len(deps) > 0 {
		rs := `{"depends_on":["` + deps[0]
		for _, d := range deps[1:] {
			rs += `","` + d
		}
		rs += `"]}`
		c.RunSettings = &rs
	}
	return c
}

// enrich (rate-limited) has output child enrich_email. ai reads the child, email reads ai,
// other reads nothing of enrich, before is earlier in the sequence, ds is a datasource.
func TestDripDownstream_LaterColumnsThatReadTheParkedColumn(t *testing.T) {
	cols := []*entities.TableColumn{
		dripCol("before", "processor", ""),
		dripCol("enrich", "processor", "", "before"),
		dripCol("enrich_email", "processor", "enrich"),
		dripCol("other", "processor", "", "before"),
		dripCol("ai", "processor", "", "enrich_email?"),
		dripCol("email", "processor", "", "ai"),
		dripCol("ds", "datasource", "", "enrich"),
	}
	jc := &entities.JobCache{Columns: map[string]*entities.TableColumn{}}
	for _, c := range cols {
		jc.Columns[c.ID] = c
		jc.ColumnSequence = append(jc.ColumnSequence, c.ID)
	}
	we := &WorkflowExecutor{}
	assert.Equal(t, []string{"ai", "email"}, we.dripDownstream(jc, "enrich", nil))
	assert.Empty(t, we.dripDownstream(jc, "email", nil))
	assert.Nil(t, we.dripDownstream(nil, "enrich", nil))
}

func dripCache(cols ...*entities.TableColumn) *entities.JobCache {
	jc := &entities.JobCache{Columns: map[string]*entities.TableColumn{}}
	for _, c := range cols {
		jc.Columns[c.ID] = c
		jc.ColumnSequence = append(jc.ColumnSequence, c.ID)
	}
	return jc
}

func TestDripDownstream_FilteredRunAndDatasource(t *testing.T) {
	jc := dripCache(dripCol("a", "processor", ""), dripCol("d", "processor", "", "a"), dripCol("src", "datasource", ""), dripCol("e", "processor", "", "src"))
	we := &WorkflowExecutor{}
	assert.Empty(t, we.dripDownstream(jc, "a", func(c *entities.TableColumn) bool { return c.ID == "d" }))
	assert.Nil(t, we.dripDownstream(jc, "src", nil))
}

// Row runs place the waterfall parent before its providers. A parked provider resumes the parent
// and its readers; providers that read the parked column bring their parent, not themselves.
func TestDripDownstream_Waterfall(t *testing.T) {
	g := "g1"
	wf := func(c *entities.TableColumn) *entities.TableColumn { c.WaterfallGroupID = &g; return c }
	jc := dripCache(
		dripCol("a", "processor", ""),
		wf(dripCol("w", "derived", "")),
		wf(dripCol("p1", "processor", "w", "a")),
		wf(dripCol("p2", "processor", "w")),
		dripCol("r", "processor", "", "w"),
	)
	we := &WorkflowExecutor{}
	assert.Equal(t, []string{"w", "r"}, we.dripDownstream(jc, "p2", nil))
	assert.Equal(t, []string{"w", "r"}, we.dripDownstream(jc, "a", nil))
}

type captureDrip struct{ got ratelimit.DripResumePayload }

func (c *captureDrip) ScheduleDripResume(_ context.Context, p ratelimit.DripResumePayload, _ time.Duration) error {
	c.got = p
	return nil
}

func TestScheduleDripRetry_StampsDownstreamFromContext(t *testing.T) {
	ds := &captureDrip{}
	ctx := ratelimit.WithDripDownstream(context.Background(), func() []string { return []string{"ai", "email"} })
	err := ratelimit.ScheduleDripRetry(ctx, ds, ratelimit.DripResumePayload{RowID: "r", ColumnID: "enrich"}, time.Second)
	assert.ErrorIs(t, err, ratelimit.ErrScheduledRetry)
	assert.Equal(t, []string{"ai", "email"}, ds.got.DownstreamColumnIDs)
}
