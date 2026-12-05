# تقرير إتمام المرحلة P11 — العملات المتعددة وأسعار الصرف

- **التاريخ:** 2026-12-04
- **الحالة:** مكتملة ومتحقق منها؛ اكتملت P11-01 وP11-02.
- **الفرع:** main
- **Commit:** لم يُنشأ commit؛ التغييرات باقية في شجرة العمل.
- **الخطة:** [P11-multi-currency-and-fx-accounting](../archive/plans/P11-multi-currency-and-fx-accounting.md)
- **السياق:** اعتمدت التنفيذ على P8/P10 وعلى البحث الرسمي [P3_MULTI_CURRENCY_FX_ACCOUNTING_OFFICIAL_RESEARCH_AR](../archive/analysis/P3_MULTI_CURRENCY_FX_ACCOUNTING_OFFICIAL_RESEARCH_AR.md).

## نتيجة المرحلة

| المهمة | الحالة | المخرجات |
| --- | --- | --- |
| `P11-01` — واجهة FX ودقة ISO 4217 | مكتملة ومتحقق منها | أضيفت `MinorUnits`, واجهة `ExchangeRateProvider`, quote بالمصدر والtimestamp، مزود same-currency، ومزود مخزّن مع سياسة fail-closed. أضيفت migration جدول `fx_rates`. |
| `P11-02` — تحويل DerivedMultiMapper والمطابقة | مكتملة ومتحقق منها | يحول المسار المشتق المبلغ إلى العملة الوظيفية ويطبق وحدات ISO 4217؛ يوزع فرق التقريب ويضمن توازن كل draft. تمرر بيانات العملة والـrate والمصدر وtimestamp عبر gateway ومقارنة المطابقة. |

## أدلة التحقق

- `go test -race ./internal/contracts/... ./internal/mapping/...` — ناجح.
- `go test -race ./internal/mapping/... ./internal/reconciliation/... ./internal/orchestration/...` — ناجح.
- `go test -race ./...` — ناجح.
- `go build ./...` — ناجح.
- `git diff --check` — ناجح.
- اختبارات USD -> SAR وJPY -> BHD بتحويل وتقريب وتوازن مضمون.

## الاعتماديات والتوازي

| المسار | المهام | الاعتمادية |
| --- | --- | --- |
| A | P11-01: MinorUnits والـprovider وfx_rates | نقطة البدء. |
| B | اختبارات المزود والـISO 4217 وmigration/store | يمكن تنفيذها بالتوازي مع الجزء العلوي من المسار لكن تحتاج واجهة A ثابتة. |
| C | P11-02: التحويل والتوزيع والمطابقة | تعتمد على اكتمال A. |
| أخير | gateway/wiring/checks والاختبارات الكاملة والتوثيق | يمكن دمج gateway بالتوازي مع wiring العامل بعد تثبيت حقول C. |

## حدود التغيير وحالة المستودع

- لم يعدل المسار التوافقي القديم `internal/mapping/mapper.go`.
- التغييرات الحالية لا تشمل إعادة تقييم أرصدة نهاية الفترة؛ ذلك مسؤولية `accountant_engine`.
- شجرة العمل غير ملتزمة ولا يوجد commit لهذه المرحلة.
