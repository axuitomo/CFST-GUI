package appcore

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/dns/dnspush"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

type dnsSelfTestStageSpec struct {
	ID      string
	TitleZH string
	TitleEN string
}

func (s dnsSelfTestStageSpec) title() string {
	return i18n.Text(s.TitleZH, s.TitleEN)
}

var dnsSelfTestStageSpecs = []dnsSelfTestStageSpec{
	{ID: "preflight", TitleZH: "配置与记录名检查", TitleEN: "Config & Record Name Check"},
	{ID: "baseline", TitleZH: "读取基线", TitleEN: "Read Baseline"},
	{ID: "reset", TitleZH: "清理残留测试记录", TitleEN: "Clean Leftover Test Records"},
	{ID: "upload", TitleZH: "上传 A + AAAA", TitleEN: "Upload A + AAAA"},
	{ID: "read", TitleZH: "读取与类型过滤校验", TitleEN: "Read & Type Filter Check"},
	{ID: "idempotent", TitleZH: "幂等重推", TitleEN: "Idempotent Re-push"},
	{ID: "replace", TitleZH: "记录换血", TitleEN: "Record Replacement"},
	{ID: "update", TitleZH: "属性（TTL）更新", TitleEN: "Attribute (TTL) Update"},
	{ID: "cname", TitleZH: "CNAME 阻塞替换", TitleEN: "CNAME Blocking & Replacement"},
	{ID: "cleanup", TitleZH: "清理测试记录", TitleEN: "Clean Up Test Records"},
	{ID: "verify", TitleZH: "终态复核", TitleEN: "Final Verification"},
}

type dnsSelfTestRun struct {
	adapter     dnsSelfTestAdapter
	allowCNAME  bool
	cleanupOK   bool
	ctx         context.Context
	protected   []dnsSelfTestRecord
	stages      []dnsSelfTestStage
	testName    string
	warnings    []string
	stageIndex  map[string]int
	wroteRecord bool
}

func (r *dnsSelfTestRun) initStages() {
	r.stageIndex = make(map[string]int, len(dnsSelfTestStageSpecs))
	r.stages = make([]dnsSelfTestStage, 0, len(dnsSelfTestStageSpecs))
	for _, definition := range dnsSelfTestStageSpecs {
		r.stageIndex[definition.ID] = len(r.stages)
		r.stages = append(r.stages, dnsSelfTestStage{
			Details: map[string]any{},
			ID:      definition.ID,
			Message: i18n.Text("未执行（前序阶段未通过）", "Not executed (previous stage failed)"),
			Status:  dnsSelfTestStatusSkipped,
			Title:   definition.title(),
		})
	}
}

func (r *dnsSelfTestRun) mark(id, status, message string, details map[string]any) {
	index, ok := r.stageIndex[id]
	if !ok {
		return
	}
	r.stages[index].Status = status
	r.stages[index].Message = message
	if details != nil {
		r.stages[index].Details = details
	}
}

func (r *dnsSelfTestRun) countStatus(status string) int {
	count := 0
	for _, stage := range r.stages {
		if stage.Status == status {
			count++
		}
	}
	return count
}

// execute runs the staged flow. Once a write has happened, every abort path
// goes through cleanup and verification so a failed run still reports residue.
func (r *dnsSelfTestRun) execute(baseTTL, altTTL int) {
	baseline, err := r.read("baseline")
	if err != nil {
		r.fail("baseline", err)
		r.cleanupOK = true
		r.mark("cleanup", dnsSelfTestStatusSkipped, i18n.Text("读取基线失败，未写入任何记录，无需清理。", "Baseline read failed; no records written, cleanup skipped."), nil)
		r.mark("verify", dnsSelfTestStatusSkipped, i18n.Text("读取基线失败，未写入任何记录，无需复核。", "Baseline read failed; no records written, verification skipped."), nil)
		return
	}
	r.protected = protectedSelfTestRecords(baseline.All)
	r.mark("baseline", dnsSelfTestStatusPassed, i18n.Textf("读取到 %d 条记录，其中托管记录 %d 条、非托管记录 %d 条。", "Read %d record(s): %d managed, %d unmanaged.", len(baseline.All), len(managedSelfTestRecords(baseline.All)), len(r.protected)), map[string]any{
		"records": len(baseline.All), "managed": len(managedSelfTestRecords(baseline.All)), "protected": len(r.protected),
	})

	if _, err := r.reset(); err != nil {
		r.fail("reset", err)
		r.cleanup(i18n.Text("残留清理失败，未进入上传阶段。", "Leftover cleanup failed; upload stage skipped."))
		r.verify()
		return
	}

	if err := r.pushStage("upload", i18n.Text("上传 A×2 + AAAA×1", "Upload A×2 + AAAA×1"), dnsSelfTestUploadIPs, baseTTL, func(summary dnspush.Summary) error {
		if summary.Created != 3 || summary.Updated != 0 || summary.Deleted != 0 {
			return errors.New(i18n.Textf("期望 created=3 updated=0 deleted=0，实际 created=%d updated=%d deleted=%d", "expected created=3 updated=0 deleted=0, got created=%d updated=%d deleted=%d", summary.Created, summary.Updated, summary.Deleted))
		}
		return nil
	}); err != nil {
		r.fail("upload", err)
		r.cleanup(i18n.Text("上传阶段失败，已尽力清理。", "Upload stage failed; best-effort cleanup done."))
		r.verify()
		return
	}

	uploaded, err := r.read("read")
	if err != nil {
		r.fail("read", err)
		r.cleanup(i18n.Text("读取校验失败，已尽力清理。", "Read check failed; best-effort cleanup done."))
		r.verify()
		return
	}
	if err := r.checkRead(uploaded, []string{"A:192.0.2.10", "A:192.0.2.11", "AAAA:2001:db8::10"}, baseTTL); err != nil {
		r.fail("read", err)
		r.cleanup(i18n.Text("读取校验失败，已尽力清理。", "Read check failed; best-effort cleanup done."))
		r.verify()
		return
	}
	r.mark("read", dnsSelfTestStatusPassed, i18n.Text("读取返回 2 条 A、1 条 AAAA，类型过滤与 TTL 正确。", "Read returned 2 A and 1 AAAA record(s); type filter and TTL verified."), map[string]any{
		"a": len(uploaded.A), "aaaa": len(uploaded.AAAA),
	})
	uploadIDs := selfTestIDSet(addressSelfTestRecords(uploaded.All))

	if err := r.pushStage("idempotent", i18n.Text("同集合重推", "Re-push same set"), dnsSelfTestUploadIPs, baseTTL, func(summary dnspush.Summary) error {
		if summary.Created != 0 || summary.Updated != 0 || summary.Deleted != 0 {
			return errors.New(i18n.Textf("期望 0/0/0，实际 created=%d updated=%d deleted=%d", "expected 0/0/0, got created=%d updated=%d deleted=%d", summary.Created, summary.Updated, summary.Deleted))
		}
		return nil
	}); err != nil {
		r.fail("idempotent", err)
		r.cleanup(i18n.Text("幂等重推失败，已尽力清理。", "Idempotent re-push failed; best-effort cleanup done."))
		r.verify()
		return
	}
	again, err := r.read("idempotent")
	if err != nil {
		r.fail("idempotent", err)
		r.cleanup(i18n.Text("幂等重推复核失败，已尽力清理。", "Idempotent re-push verification failed; best-effort cleanup done."))
		r.verify()
		return
	}
	if !equalStringSlices(uploadIDs, selfTestIDSet(addressSelfTestRecords(again.All))) {
		r.fail("idempotent", errors.New(i18n.Textf("重推后记录 id 集合发生变化：%v → %v", "Record ID set changed after re-push: %v -> %v", uploadIDs, selfTestIDSet(addressSelfTestRecords(again.All)))))
		r.cleanup(i18n.Text("幂等重推复核失败，已尽力清理。", "Idempotent re-push verification failed; best-effort cleanup done."))
		r.verify()
		return
	}
	r.mark("idempotent", dnsSelfTestStatusPassed, i18n.Text("同集合重推 0/0/0，记录 id 与内容均未变化。", "Idempotent re-push resulted in 0/0/0; record IDs and contents unchanged."), map[string]any{"ids": uploadIDs})

	if err := r.pushStage("replace", i18n.Text("A×1 + AAAA×1 换血", "Replace with A×1 + AAAA×1"), dnsSelfTestReplaceIPs, baseTTL, func(summary dnspush.Summary) error {
		if summary.Created != 2 || summary.Updated != 0 || summary.Deleted != 3 {
			return errors.New(i18n.Textf("期望 created=2 updated=0 deleted=3，实际 created=%d updated=%d deleted=%d", "expected created=2 updated=0 deleted=3, got created=%d updated=%d deleted=%d", summary.Created, summary.Updated, summary.Deleted))
		}
		return nil
	}); err != nil {
		r.fail("replace", err)
		r.cleanup(i18n.Text("换血阶段失败，已尽力清理。", "Replacement stage failed; best-effort cleanup done."))
		r.verify()
		return
	}
	replaced, err := r.read("replace")
	if err != nil {
		r.fail("replace", err)
		r.cleanup(i18n.Text("换血复核失败，已尽力清理。", "Replacement verification failed; best-effort cleanup done."))
		r.verify()
		return
	}
	if err := r.checkRead(replaced, []string{"A:198.51.100.20", "AAAA:2001:db8::20"}, baseTTL); err != nil {
		r.fail("replace", err)
		r.cleanup(i18n.Text("换血复核失败，已尽力清理。", "Replacement verification failed; best-effort cleanup done."))
		r.verify()
		return
	}
	oldIDs := uploadIDs
	if anyIDPresent(oldIDs, selfTestIDSet(addressSelfTestRecords(replaced.All))) {
		r.fail("replace", errors.New(i18n.Text("换血后仍存在旧记录 id", "Old record IDs still present after replacement")))
		r.cleanup(i18n.Text("换血复核失败，已尽力清理。", "Replacement verification failed; best-effort cleanup done."))
		r.verify()
		return
	}
	r.mark("replace", dnsSelfTestStatusPassed, i18n.Text("旧 3 条全部消失，新 2 条写入，符合「换 IP = 新建 + 删除」。", "All 3 old records removed and 2 new records written."), map[string]any{
		"new_ids": selfTestIDSet(addressSelfTestRecords(replaced.All)),
	})

	updateIDs := selfTestIDSet(addressSelfTestRecords(replaced.All))
	if err := r.pushStage("update", i18n.Textf("同内容，TTL %d → %d", "Same contents, TTL %d -> %d", baseTTL, altTTL), dnsSelfTestReplaceIPs, altTTL, func(summary dnspush.Summary) error {
		if summary.Created != 0 || summary.Updated != 2 || summary.Deleted != 0 {
			return errors.New(i18n.Textf("期望 created=0 updated=2 deleted=0，实际 created=%d updated=%d deleted=%d", "expected created=0 updated=2 deleted=0, got created=%d updated=%d deleted=%d", summary.Created, summary.Updated, summary.Deleted))
		}
		return nil
	}); err != nil {
		r.fail("update", err)
		r.cleanup(i18n.Text("属性更新失败，已尽力清理。", "Attribute update failed; best-effort cleanup done."))
		r.verify()
		return
	}
	updated, err := r.read("update")
	if err != nil {
		r.fail("update", err)
		r.cleanup(i18n.Text("属性更新复核失败，已尽力清理。", "Attribute update verification failed; best-effort cleanup done."))
		r.verify()
		return
	}
	if err := r.checkRead(updated, []string{"A:198.51.100.20", "AAAA:2001:db8::20"}, altTTL); err != nil {
		r.fail("update", err)
		r.cleanup(i18n.Text("属性更新复核失败，已尽力清理。", "Attribute update verification failed; best-effort cleanup done."))
		r.verify()
		return
	}
	if !equalStringSlices(updateIDs, selfTestIDSet(addressSelfTestRecords(updated.All))) {
		r.fail("update", errors.New(i18n.Textf("属性更新后记录 id 发生变化：%v → %v", "Record IDs changed after attribute update: %v -> %v", updateIDs, selfTestIDSet(addressSelfTestRecords(updated.All)))))
		r.cleanup(i18n.Text("属性更新复核失败，已尽力清理。", "Attribute update verification failed; best-effort cleanup done."))
		r.verify()
		return
	}
	r.mark("update", dnsSelfTestStatusPassed, i18n.Textf("原地更新 2 条，id 不变，TTL=%d。", "Updated 2 records in place with unchanged IDs, TTL=%d.", altTTL), map[string]any{"ids": updateIDs, "ttl": altTTL})

	if err := r.runCNAMEStage(baseTTL); err != nil {
		r.fail("cname", err)
		r.cleanup(i18n.Text("CNAME 阶段失败，已尽力清理。", "CNAME stage failed; best-effort cleanup done."))
		r.verify()
		return
	}

	residue, err := r.read("cleanup")
	if err == nil {
		if deleted, deleteErr := r.deleteManaged(residue.All); deleteErr != nil {
			err = deleteErr
		} else {
			r.cleanupOK = true
			r.mark("cleanup", dnsSelfTestStatusPassed, i18n.Textf("已删除 %d 条测试记录。", "Deleted %d test record(s).", deleted), map[string]any{"deleted": deleted})
		}
	}
	if err != nil {
		r.fail("cleanup", err)
		r.verify()
		return
	}
	final, err := r.read("verify")
	if err != nil {
		r.fail("verify", err)
		return
	}
	if err := r.checkFinal(final); err != nil {
		r.fail("verify", err)
		return
	}
	r.mark("verify", dnsSelfTestStatusPassed, i18n.Textf("测试记录名已回到基线：托管记录 0 条，保留非托管记录 %d 条。", "Test record name returned to baseline: 0 managed records, %d unmanaged record(s) preserved.", len(r.protected)), map[string]any{
		"remaining": len(final.All), "protected": len(r.protected),
	})
}

func (r *dnsSelfTestRun) runCNAMEStage(ttl int) error {
	started := time.Now()
	before, err := r.read("cname")
	if err != nil {
		r.stages[r.stageIndex["cname"]].DurationMS = time.Since(started).Milliseconds()
		return err
	}
	if _, err := r.deleteManaged(before.All); err != nil {
		r.stages[r.stageIndex["cname"]].DurationMS = time.Since(started).Milliseconds()
		return fmt.Errorf("%s: %w", i18n.Text("为 CNAME 测试清理地址记录失败", "failed to clear address records for CNAME test"), err)
	}
	createCtx, cancelCreate := r.stageTimeout()
	_, err = r.adapter.CreateCNAME(createCtx, dnsSelfTestCNAMETarget, ttl)
	cancelCreate()
	if err != nil {
		r.mark("cname", dnsSelfTestStatusSkipped, i18n.Text("平台拒绝在测试记录名上创建 CNAME，已跳过：", "Provider refused to create CNAME on test record name; skipped: ")+err.Error(), nil)
		r.warnings = append(r.warnings, i18n.Text("CNAME 阻塞替换已跳过：", "CNAME blocking check skipped: ")+err.Error())
		return nil
	}
	r.wroteRecord = true
	afterCreate, err := r.read("cname")
	if err != nil {
		r.stages[r.stageIndex["cname"]].DurationMS = time.Since(started).Milliseconds()
		return fmt.Errorf("%s: %w", i18n.Text("创建 CNAME 后读取失败", "failed to read after creating CNAME"), err)
	}
	if len(recordsBySelfTestType(afterCreate.All, dnspush.RecordTypeCNAME)) != 1 {
		r.stages[r.stageIndex["cname"]].DurationMS = time.Since(started).Milliseconds()
		return errors.New(i18n.Text("创建 CNAME 后未读到唯一 CNAME 记录", "did not read a single CNAME record after creation"))
	}
	pushCtx, cancelPush := r.stageTimeout()
	summary, warnings, err := r.adapter.Push(pushCtx, strings.Join(dnsSelfTestCNAMEIPs, ","), ttl)
	cancelPush()
	r.warnings = append(r.warnings, warnings...)
	if !r.allowCNAME {
		if err == nil {
			r.stages[r.stageIndex["cname"]].DurationMS = time.Since(started).Milliseconds()
			return errors.New(i18n.Textf("未启用「允许修改 CNAME」，但存在 CNAME 时推送未被拒绝（created=%d deleted=%d updated=%d）", "Allow CNAME Modification is disabled, yet push succeeded with existing CNAME (created=%d deleted=%d updated=%d)", summary.Created, summary.Deleted, summary.Updated))
		}
		if !errors.Is(err, dnspush.ErrCNAMEProtected) {
			r.stages[r.stageIndex["cname"]].DurationMS = time.Since(started).Milliseconds()
			return fmt.Errorf("%s: %w", i18n.Text("未启用「允许修改 CNAME」，但返回了非拦截错误", "Allow CNAME Modification is disabled, yet returned a non-protection error"), err)
		}
		after, readErr := r.read("cname")
		if readErr != nil {
			r.stages[r.stageIndex["cname"]].DurationMS = time.Since(started).Milliseconds()
			return fmt.Errorf("%s: %w", i18n.Text("CNAME 被拒绝后读取失败", "failed to read after CNAME protection error"), readErr)
		}
		if len(managedSelfTestRecords(after.All)) != 1 || len(recordsBySelfTestType(after.All, dnspush.RecordTypeCNAME)) != 1 {
			r.stages[r.stageIndex["cname"]].DurationMS = time.Since(started).Milliseconds()
			return errors.New(i18n.Textf("未启用「允许修改 CNAME」时 CNAME 应保持原样，实际托管记录为 %s", "CNAME should remain untouched when Allow CNAME Modification is disabled; found managed records: %s", selfTestRecordList(managedSelfTestRecords(after.All))))
		}
		r.mark("cname", dnsSelfTestStatusPassed, i18n.Text("未启用「允许修改 CNAME」：推送被拒绝，CNAME 未被删除。", "Allow CNAME Modification disabled: push rejected and CNAME preserved."), map[string]any{
			"allow_cname": false, "cname_preserved": true, "error": err.Error(),
		})
		r.stages[r.stageIndex["cname"]].DurationMS = time.Since(started).Milliseconds()
		return nil
	}
	if err != nil {
		r.stages[r.stageIndex["cname"]].DurationMS = time.Since(started).Milliseconds()
		return fmt.Errorf("%s: %w", i18n.Text("存在 CNAME 时推送失败", "push failed while CNAME existed"), err)
	}
	if summary.Created != 2 || summary.Deleted != 1 || summary.Updated != 0 {
		r.stages[r.stageIndex["cname"]].DurationMS = time.Since(started).Milliseconds()
		return errors.New(i18n.Textf("期望 created=2 deleted=1 updated=0，实际 created=%d deleted=%d updated=%d", "expected created=2 deleted=1 updated=0, got created=%d deleted=%d updated=%d", summary.Created, summary.Deleted, summary.Updated))
	}
	after, err := r.read("cname")
	if err != nil {
		r.stages[r.stageIndex["cname"]].DurationMS = time.Since(started).Milliseconds()
		return fmt.Errorf("%s: %w", i18n.Text("CNAME 替换后读取失败", "failed to read after replacing CNAME"), err)
	}
	if len(recordsBySelfTestType(after.All, dnspush.RecordTypeCNAME)) != 0 {
		r.stages[r.stageIndex["cname"]].DurationMS = time.Since(started).Milliseconds()
		return errors.New(i18n.Text("CNAME 替换后仍存在 CNAME 记录", "CNAME record still exists after replacement"))
	}
	if err := r.checkRead(after, []string{"A:203.0.113.30", "AAAA:2001:db8::30"}, ttl); err != nil {
		r.stages[r.stageIndex["cname"]].DurationMS = time.Since(started).Milliseconds()
		return fmt.Errorf("%s: %w", i18n.Text("CNAME 替换后地址记录不正确", "address records incorrect after CNAME replacement"), err)
	}
	r.mark("cname", dnsSelfTestStatusPassed, i18n.Text("CNAME 先被删除，再写入 A/AAAA；终态无 CNAME。", "CNAME deleted first, then A/AAAA written; no CNAME remains."), map[string]any{
		"created": 2, "deleted": 1,
	})
	r.stages[r.stageIndex["cname"]].DurationMS = time.Since(started).Milliseconds()
	return nil
}
