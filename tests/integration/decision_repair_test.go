//go:build integration

package integration

import (
	"context"
	_ "embed"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/guiofsaints/wslab/database/migrations"
	"github.com/guiofsaints/wslab/internal/platform/database"
)

// WSLAB-P04-CORRECTIONS T06: migration 00004 repairs the per-execution
// decision binding on the earlier 00003 draft, changes nothing on the final
// 00003 schema, refuses existing cross-execution rows with a bounded
// diagnostic, and is safe to run again.

// earlier00003 is 00003 exactly as committed in 59efe76, the draft that the
// retained local-dev volume applied (decision bound by decision_id alone).
//
//go:embed testdata/earlier-00003/00003_durable_followups.sql
var earlier00003 []byte

// through3 returns migrations 1-3: the checkout's 00001-00002 and either the
// earlier 00003 draft or the final 00003.
func through3(t *testing.T, earlier bool) fs.FS {
	t.Helper()
	set := fstest.MapFS{}
	for _, n := range []string{"00001_foundation_ownership.sql", "00002_tenancy_and_contacts.sql", "00003_durable_followups.sql"} {
		b, err := fs.ReadFile(migrations.FS, n)
		if err != nil {
			t.Fatal(err)
		}
		set[n] = &fstest.MapFile{Data: b}
	}
	if earlier {
		set["00003_durable_followups.sql"] = &fstest.MapFile{Data: earlier00003}
	}
	return set
}

// lines returns the first column of q, one row per element.
func (f journeyFx) lines(t *testing.T, q string) []string {
	t.Helper()
	rows, err := f.admin.Query(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// decisionConstraints are the effective definitions on the three tables.
func (f journeyFx) decisionConstraints(t *testing.T) []string {
	return f.lines(t, `SELECT conrelid::regclass || ' ' || conname || ' ' || pg_get_constraintdef(oid) || ' valid=' || convalidated
		FROM pg_constraint WHERE contype IN ('p', 'u', 'f') AND conrelid IN ('wslab_customer_service.decisions'::regclass,
			'wslab_customer_service.commands'::regclass, 'wslab_customer_service.followups'::regclass) ORDER BY 1`)
}

// preserved fingerprints every row, owner, table and column grant of the
// business schemas.
func (f journeyFx) preserved(t *testing.T) []string {
	out := f.lines(t, `SELECT c.relname || ' owner=' || c.relowner::regrole || ' acl=' || coalesce(c.relacl::text, '') || ' cols=' ||
			coalesce((SELECT string_agg(a.attname || a.attacl::text, ',' ORDER BY a.attname) FROM pg_attribute a
				WHERE a.attrelid = c.oid AND a.attacl IS NOT NULL), '')
		FROM pg_class c WHERE c.relnamespace IN ('wslab_customer_service'::regnamespace, 'integration'::regnamespace) AND c.relkind = 'r'
		ORDER BY 1`)
	for _, tbl := range []string{"executions", "proposals", "decisions", "commands", "followups", "execution_events", "attempts"} {
		out = append(out, f.lines(t, `SELECT '`+tbl+` ' || count(*) || ' ' || coalesce(md5(string_agg(x::text, '|' ORDER BY x::text)), '')
			FROM wslab_customer_service.`+tbl+` x`)...)
	}
	return append(out, f.lines(t, `SELECT 'outbox ' || count(*) || ' ' || coalesce(md5(string_agg(x::text, '|' ORDER BY x::text)), '')
		FROM integration.outbox x`)...)
}

// migrateP04 migrates within the integrated P04 migration set (00001-00004):
// the 00004 repair is judged on the schema it was written for.
func (f journeyFx) migrateP04(t *testing.T) (database.MigrateResult, error) {
	t.Helper()
	cfg := migrateCfg(f.pg, f.db, envA)
	cfg.Migrations = through4(t)
	return database.Migrate(context.Background(), cfg)
}

// seedP04 creates one approved-and-completed and one prepared execution
// (the P04 rows the repair must preserve) and copies them into f, whose
// schema predates the current application code (WSLAB-P05 adds columns
// the code writes). The rows are produced by the real application on a
// current-schema twin and copied column by column: columns the older
// schema lacks are dropped, nothing is invented.
func (f journeyFx) seedP04(t *testing.T) (approved, prepared string) {
	t.Helper()
	twin := newJourney(t)
	approved = twin.approved(t, 70)
	acc, _ := twin.prepared(t, 72)
	f.copyRows(t, twin)
	return approved, acc.ExecutionID
}

// copyRows copies every business row of src into the tables f has (as
// the superuser, triggers off), keeping identity values.
func (f journeyFx) copyRows(t *testing.T, src journeyFx) {
	t.Helper()
	ctx := context.Background()
	tables := f.lines(t, `SELECT table_schema || '.' || table_name FROM information_schema.tables
		WHERE table_type = 'BASE TABLE' AND (table_schema = 'integration' OR (table_schema = 'wslab_customer_service' AND table_name <> 'contacts'))
		ORDER BY 1`)
	c := f.pg.Superuser(ctx, t, f.db)
	defer func() { _ = c.Close(ctx) }()
	if _, err := c.Exec(ctx, `SET session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	for _, tbl := range tables {
		var rows string
		if err := src.admin.QueryRow(ctx, `SELECT coalesce(json_agg(x), '[]')::text FROM `+tbl+` x`).Scan(&rows); err != nil {
			t.Fatalf("read %s: %v", tbl, err)
		}
		if _, err := c.Exec(ctx, `INSERT INTO `+tbl+` OVERRIDING SYSTEM VALUE SELECT * FROM json_populate_recordset(NULL::`+tbl+`, $1::json)`,
			rows); err != nil {
			t.Fatalf("copy %s: %v", tbl, err)
		}
		// Identity sequences move past every copied value.
		if _, err := c.Exec(ctx, `SELECT setval(pg_get_serial_sequence($1, a.attname), 1000000, false)
			FROM pg_attribute a WHERE a.attrelid = $1::regclass AND a.attidentity <> '' AND NOT a.attisdropped`, tbl); err != nil {
			t.Fatalf("identity %s: %v", tbl, err)
		}
	}
}

func (f journeyFx) migrateAll(t *testing.T) (database.MigrateResult, error) {
	t.Helper()
	return database.Migrate(context.Background(), migrateCfg(f.pg, f.db, envA))
}

// approved runs one execution through approval and its effect, so commands
// and followups hold decision references.
func (f journeyFx) approved(t *testing.T, req int) string {
	t.Helper()
	acc, ref := f.prepared(t, req)
	if _, err := f.decide(web(itOpA), acc.ExecutionID, 1, "approve", req+1); err != nil {
		t.Fatal(err)
	}
	if r, err := f.svc.CompleteFollowup(context.Background(), ref); err != nil || r.State != "succeeded" {
		t.Fatalf("complete: %+v %v", r, err)
	}
	return acc.ExecutionID
}

// crossBinding tries to bind execution b's effect and command to execution
// a's decision.
func (f journeyFx) crossBinding(t *testing.T, a, b string) (effect, command error) {
	t.Helper()
	ctx := context.Background()
	var decisionA string
	if err := f.admin.QueryRow(ctx, `SELECT decision_id::text FROM wslab_customer_service.decisions WHERE execution_id = $1`, a).Scan(&decisionA); err != nil {
		t.Fatal(err)
	}
	_, effect = f.admin.Exec(ctx, `INSERT INTO wslab_customer_service.followups (followup_id, environment_id, tenant_id, execution_id, contact_id,
		proposal_revision, content_hash, decision_id, created_at)
		SELECT gen_random_uuid(), environment_id, tenant_id, execution_id, contact_id, 1, 'sha256:' || repeat('0', 64), $2, clock_timestamp()
		FROM wslab_customer_service.executions WHERE execution_id = $1`, b, decisionA)
	_, command = f.admin.Exec(ctx, `INSERT INTO wslab_customer_service.commands (environment_id, tenant_id, operation, request_id,
		subject_id, hash_version, request_hash, execution_id, decision_id)
		SELECT environment_id, tenant_id, 'decide_followup', gen_random_uuid(), subject_id, 1, request_hash, execution_id, $2
		FROM wslab_customer_service.executions WHERE execution_id = $1`, b, decisionA)
	return effect, command
}

func has(defs []string, part string) bool {
	return slices.ContainsFunc(defs, func(d string) bool { return strings.Contains(d, part) })
}

const (
	compositeCommands  = "commands_execution_id_decision_id_fkey FOREIGN KEY (execution_id, decision_id) REFERENCES wslab_customer_service.decisions(execution_id, decision_id) valid=true"
	compositeFollowups = "followups_execution_id_decision_id_fkey FOREIGN KEY (execution_id, decision_id) REFERENCES wslab_customer_service.decisions(execution_id, decision_id) valid=true"
	decisionPairKey    = "decisions_execution_id_decision_id_key UNIQUE (execution_id, decision_id) valid=true"
)

func TestDecisionBindingRepairUpgradesEarlierSchemaInPlace(t *testing.T) {
	f := newJourneyOn(t, through3(t, true))
	before := f.decisionConstraints(t)
	if has(before, "execution_id_decision_id") || !has(before, "followups_decision_id_fkey FOREIGN KEY (decision_id)") {
		t.Fatalf("not the earlier schema: %v", before)
	}
	a, b := f.seedP04(t)
	rows := f.preserved(t)

	res, err := f.migrateP04(t)
	if err != nil || !slices.Equal(res.Applied, []int64{4}) || res.Version != 4 {
		t.Fatalf("upgrade: %+v %v", res, err)
	}
	after := f.decisionConstraints(t)
	for _, want := range []string{compositeCommands, compositeFollowups, decisionPairKey,
		// The earlier single-column keys stay: implied by the composite ones.
		"commands_decision_id_fkey FOREIGN KEY (decision_id)", "followups_decision_id_fkey FOREIGN KEY (decision_id)"} {
		if !has(after, want) {
			t.Fatalf("missing %q after repair: %v", want, after)
		}
	}
	if got := f.preserved(t); !slices.Equal(got, rows) {
		t.Fatalf("rows, owners or grants changed:\n%v\n%v", rows, got)
	}
	effect, command := f.crossBinding(t, a, b)
	if !isCode(effect, "23503") || !isCode(command, "23503") {
		t.Fatalf("cross-execution binding after repair: effect=%v command=%v", effect, command)
	}

	// Repeated startup migration and a direct re-run of the repair change nothing.
	if res, err := f.migrateP04(t); err != nil || len(res.Applied) != 0 || res.Version != 4 {
		t.Fatalf("rerun: %+v %v", res, err)
	}
	if _, err := f.admin.Exec(context.Background(), repairBody(t)); err != nil {
		t.Fatalf("direct re-run: %v", err)
	}
	if got := f.decisionConstraints(t); !slices.Equal(got, after) {
		t.Fatalf("re-run changed constraints:\n%v\n%v", after, got)
	}
}

func TestDecisionBindingRepairRefusesCrossExecutionRows(t *testing.T) {
	f := newJourneyOn(t, through3(t, true))
	a, b := f.seedP04(t)
	// The earlier schema accepts the defect this repair closes.
	if effect, command := f.crossBinding(t, a, b); effect != nil || command != nil {
		t.Fatalf("earlier schema refused the cross binding: effect=%v command=%v", effect, command)
	}
	before, rows := f.decisionConstraints(t), f.preserved(t)

	_, err := f.migrateP04(t)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23503" ||
		!strings.Contains(pgErr.Message, "wslab_customer_service.commands has 1 row(s) bound to a decision of another execution (first execution "+b+")") {
		t.Fatalf("repair over a cross-execution row: %v", err)
	}
	if got := f.lines(t, `SELECT max(version_id)::text FROM goose_db_version`); got[0] != "3" {
		t.Fatalf("schema version moved to %s", got[0])
	}
	if !slices.Equal(f.decisionConstraints(t), before) || !slices.Equal(f.preserved(t), rows) {
		t.Fatal("a refused repair changed the schema or the data")
	}
}

func TestDecisionBindingRepairOnFinalAndFreshSchemas(t *testing.T) {
	final := newJourneyOn(t, through3(t, false))
	before := final.decisionConstraints(t)
	res, err := final.migrateP04(t)
	if err != nil || !slices.Equal(res.Applied, []int64{4}) {
		t.Fatalf("final upgrade: %+v %v", res, err)
	}
	if got := final.decisionConstraints(t); !slices.Equal(got, before) {
		t.Fatalf("repair changed an already-final schema:\n%v\n%v", before, got)
	}
	fresh := newJourney(t)
	if got := fresh.decisionConstraints(t); !slices.Equal(got, before) {
		t.Fatalf("fresh schema differs from the final one:\n%v\n%v", before, got)
	}
	for _, want := range []string{compositeCommands, compositeFollowups, decisionPairKey} {
		if !has(before, want) {
			t.Fatalf("final schema lacks %q", want)
		}
	}
	a := fresh.approved(t, 70)
	b, _ := fresh.prepared(t, 72)
	if effect, command := fresh.crossBinding(t, a, b.ExecutionID); !isCode(effect, "23503") || !isCode(command, "23503") {
		t.Fatalf("fresh cross-execution binding: effect=%v command=%v", effect, command)
	}
}

// The repair judges effective definitions: an equivalent key that is NOT
// VALID is validated, and a same-named key with another definition stops it.
func TestDecisionBindingRepairChecksEffectiveDefinitions(t *testing.T) {
	ctx := context.Background()
	notValid := newJourneyOn(t, through3(t, true))
	notValid.seedP04(t)
	for _, q := range []string{
		`ALTER TABLE wslab_customer_service.decisions ADD CONSTRAINT decisions_pair UNIQUE (decision_id, execution_id)`,
		`ALTER TABLE wslab_customer_service.commands ADD CONSTRAINT commands_pair_fkey FOREIGN KEY (decision_id, execution_id)
			REFERENCES wslab_customer_service.decisions (decision_id, execution_id) NOT VALID`,
	} {
		if _, err := notValid.admin.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := notValid.migrateP04(t); err != nil {
		t.Fatalf("repair with a NOT VALID equivalent key: %v", err)
	}
	defs := notValid.decisionConstraints(t)
	if !has(defs, "commands_pair_fkey FOREIGN KEY (decision_id, execution_id) REFERENCES wslab_customer_service.decisions(decision_id, execution_id) valid=true") ||
		has(defs, "commands_execution_id_decision_id_fkey") || has(defs, "decisions_execution_id_decision_id_key") || !has(defs, compositeFollowups) {
		t.Fatalf("effective-definition repair: %v", defs)
	}

	cascade := newJourneyOn(t, through3(t, true))
	if _, err := cascade.admin.Exec(ctx, `ALTER TABLE wslab_customer_service.decisions ADD CONSTRAINT decisions_execution_id_decision_id_key
			UNIQUE (execution_id, decision_id);
		ALTER TABLE wslab_customer_service.followups ADD CONSTRAINT followups_execution_id_decision_id_fkey FOREIGN KEY (execution_id, decision_id)
			REFERENCES wslab_customer_service.decisions (execution_id, decision_id) ON DELETE CASCADE`); err != nil {
		t.Fatal(err)
	}
	_, err := cascade.migrateP04(t)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42P16" || !strings.Contains(pgErr.Message, "has an unexpected definition") {
		t.Fatalf("same-named key with another definition: %v", err)
	}
}

// repairBody is the DO block of 00004, for a direct re-run.
func repairBody(t *testing.T) string {
	t.Helper()
	b, err := fs.ReadFile(migrations.FS, "00004_decision_binding_repair.sql")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	start := strings.Index(s, "-- +goose StatementBegin\n")
	end := strings.Index(s, "-- +goose StatementEnd")
	if start < 0 || end < start {
		t.Fatal("00004 has no statement block")
	}
	return s[start+len("-- +goose StatementBegin\n") : end]
}
