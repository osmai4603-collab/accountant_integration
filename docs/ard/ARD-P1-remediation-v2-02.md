# سجل القرار والتنفيذ - P1-02 إلغاء نداء GetStatus المزدوج

- التاريخ: 2026-12-08
- المهمة: P1-02
- المرحلة: P1
- الحالة: منفذة ومتحققة؛ معتمدة ضمن المرحلة P1
- النتيجة المعمارية: ARCH-003

## التنفيذ والتحقق

- يحتفظ مسار PENDING بحالة الابتداء ويجتاز مباشرة إلى Submit في [internal/orchestration/ufis_posting.go](../../internal/orchestration/ufis_posting.go).
- يبقى status lookup حاصراً لمسار الاستئناف لحالات SUBMITTED أو RECONCILIATION_REQUIRED.
- يتحقق اختبار [internal/orchestration/ufis_processor_test.go](../../internal/orchestration/ufis_processor_test.go) من صفر Status lookup ومسند Submit واحد لمسار PENDING.

## الأدلة

- نجح `go test -race -count=1 ./internal/orchestration ./tests/contract`.
- نجح `go test -race -count=1 ./...`.
