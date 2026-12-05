# خطة تنفيذ المهمة `P14-01` — إزالة الاعتماد المحلي على المحرك والتحقق من البناء المعزول

> [!NOTE] خطة مكتملة/مؤرشفة
> هذه الوثيقة خطة تنفيذ تاريخية مكتملة. الحالة المعتمدة الحالية في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق في [docs/ard/](../../ard/).

- **المرجع:** [P14-production-blockers-and-ci-cd.md](P14-production-blockers-and-ci-cd.md) · [post_evaluation_remediation_impl_plan.md](post_evaluation_remediation_impl_plan.md)
- **التاريخ:** 2026-12-04
- **الحالة:** مكتملة

---

## 1. تشخيص الوضع الراهن قبل التنفيذ

1. يحتوي [go.mod](../../../go.mod) على:
   - `require github.com/osmai4603-collab/accounting_engine v0.0.0`
   - `replace github.com/osmai4603-collab/accounting_engine => ../accountant_engine`
2. المستودع الشقيق `../accountant_engine` يشير `origin` الخاص به إلى `https://github.com/osmai4603-collab/accountant_engine.git` (مستودع عام على GitHub، آخر commit على `main` هو `215cec6` — `3.85`)، ولا توجد عليه أي وسوم (`tags`) منشورة على `origin`.
3. يوجد تعارض تقنيان في `../accountant_engine`:
   - **تعارض مسار الوحدة مع المستودع:** `../accountant_engine/go.mod` يعرّف `module github.com/osmai4603-collab/accounting_engine` بينما المستودع البعيد الفعلي له هو `accountant_engine` (يوجد مستودع منفصل قديم باسم `accounting_engine` على GitHub عند commit مختلف `bed5da22` بلا وسوم).
   - **قاعدة Go Modules للإصدارات `v2+`:** أي وسم يبدأ بـ `v3.x.x` (مثل `v3.81.0` أو `v3.85.0`) يتطلب أن ينتهي مسار الوحدة في `go.mod` باللاحقة `/v3`، وإلا يرفضه `go get`.

---

## 2. القرار الهندسي المعتمد للتنفيذ

- **المستودع الرسمي للمحرك:** `github.com/osmai4603-collab/accountant_engine` (المرتبط فعلياً بـ `../accountant_engine`).
- **توحيد مسار الوحدة:** تحديث `module` في `../accountant_engine/go.mod` وعبارات `import` الداخلية في `../accountant_engine` وفي `accountant_integration` من `github.com/osmai4603-collab/accounting_engine` إلى `github.com/osmai4603-collab/accountant_engine`.
- **الإصدار المنشور:** نشر وسم `v1.0.0` (متوافق مع SemVer دون الحاجة لإضافة لاحقة `/v3` إلى كل مسار استيراد).

---

## 3. خطوات التنفيذ التفصيلية

### الخطوة 1: تجهيز ونشر الإصدار في `../accountant_engine`

1. التحقق من نظافة شجرة العمل في `../accountant_engine` وتشغيل `go vet ./...` و`go test ./...` كخط أساس.
2. تحديث `go.mod` وملفات `.go` في `../accountant_engine` لتوحيد مسار الوحدة إلى `github.com/osmai4603-collab/accountant_engine`.
3. التحقق من نجاح `go vet ./...` و`go test ./...` في `../accountant_engine` بعد التحديث.
4. عمل commit للتغيير، ودفعه إلى `origin/main`، ثم إنشاء ودفع الوسم `v1.0.0` إلى `origin`.
5. التحقق من توفر `github.com/osmai4603-collab/accountant_engine@v1.0.0` عبر `git ls-remote --tags origin` وGo Proxy.

### الخطوة 2: إزالة `replace` وتثبيت الإصدار في `accountant_integration`

1. إزالة سطر `replace` من [go.mod](../../../go.mod).
2. تحديث عبارات `import` في `accountant_integration` من `github.com/osmai4603-collab/accounting_engine` إلى `github.com/osmai4603-collab/accountant_engine`.
3. تشغيل `go get github.com/osmai4603-collab/accountant_engine@v1.0.0` و`go mod tidy` لتحديث [go.mod](../../../go.mod) و`go.sum`.

### الخطوة 3: التحقق في بيئة معزولة تماماً (`Isolated Checkout`)

1. استنساخ `accountant_integration` (أو نسخ نسخة العمل الحالية دون `../accountant_engine`) إلى مسار مؤقت معزول (مثل `/tmp/p14-01-isolated`) لا يحتوي أي مستودع شقيق.
2. التأكد من خلو `go.mod` في النسخة المعزولة من أي توجيه `replace`.
3. تشغيل أوامر القبول في المسار المعزول:
   - `go build ./...`
   - `go vet ./...`
   - `go test -race -p 1 -count=1 ./...`
   - `git diff --check`

### الخطوة 4: التوثيق وإغلاق المهمة

1. إنشاء تقرير التحقق [ARD-P14-01.md](../../ard/ARD-P14-01.md) وتضمين نتائج البناء والاختبار المعزول والوسم المنشور.
2. تحديث حالة `P13-01` في [P13-completion-report.md](../../ard/P13-completion-report.md) بالإشارة إلى `ARD-P14-01`.
3. تحديث حالة `P14-01` في [post_evaluation_remediation_impl_plan.md](post_evaluation_remediation_impl_plan.md) ومعايير القبول في [P14-production-blockers-and-ci-cd.md](P14-production-blockers-and-ci-cd.md).

---

## 4. معايير القبول

- [x] نشر الوسم `v1.0.0` من `github.com/osmai4603-collab/accountant_engine` على `origin` بنجاح.
- [x] خلو [go.mod](../../../go.mod) من أي توجيه `replace` لمسار محلي.
- [x] نجاح `go build ./...` و`go vet ./...` في checkout معزول تماماً عن المستودع الشقيق.
- [x] نجاح `go test -race -p 1 -count=1 ./...` في البيئة المعزولة.
- [x] توثيق النتيجة في `docs/ard/ARD-P14-01.md` وتحديث `P13-completion-report.md` والخطط.
