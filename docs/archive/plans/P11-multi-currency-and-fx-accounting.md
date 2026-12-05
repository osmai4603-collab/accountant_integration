# تفاصيل المرحلة `P11` — دعم العملات المتعددة وأسعار الصرف (`Multi-Currency & FX`)

> [!NOTE] خطة مكتملة/مؤرشفة
> هذه الوثيقة خطة تنفيذ تاريخية مكتملة. الحالة المعتمدة الحالية في [CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md) وسجلات الإغلاق في [docs/ard/](../../ard/).

- **الحالة:** مكتملة ومتحقق منها بعد P10
- **المرجع البحثي:** [P3_MULTI_CURRENCY_FX_ACCOUNTING_OFFICIAL_RESEARCH_AR.md](../../analysis/P3_MULTI_CURRENCY_FX_ACCOUNTING_OFFICIAL_RESEARCH_AR.md)
- **هدف المرحلة:** إزالة قيد العملة الواحدة (`1:1`) في مسار `UFIS` ودعم ترجمة المعاملات بالعملات الأجنبية وفق `IAS 21` و`ISO 4217` مع حفظ التوازن والدقة وتوثيق مصدر سعر الصرف.
- **الاعتماد على المرحلة السابقة:** `P8` (معتمدة).

---

## `P11-01` — تصميم منفذ `ExchangeRateProvider` ودقة `ISO 4217`

1. **المشكلة التي تحلها:** يرفض [internal/mapping/derived.go](../../../internal/mapping/derived.go#L178-L190) أي حدث تختلف عملته عن `FunctionalCurrency` أو يحدد `ExchangeRateSource` غير فارغ.
2. **الهدف الذي تحققه:** توفير منفذ `ExchangeRateProvider` مستقل وحتمي يجلب سعر الصرف الفوري في `EffectiveAt` وفق `IAS 21.21–22`، مع دوال تقريب ملتزمة بالوحدات الصغرى في `ISO 4217`.
3. **نطاق المهمة:**
   - *داخل النطاق:* `internal/contracts/money.go` (أو حزمة مساعدة للعملات/ISO 4217)، و`internal/mapping/fx.go` (الواجهة والمزودات)، واختبارات الوحدة.
   - *خارج النطاق:* إعادة تقييم الأرصدة الدورية نهاية الفترة (مسؤولية `accountant_engine`).
4. **خطوات التنفيذ:**
   1. إضافة جدول الوحدات الصغرى للعملات وفق `ISO 4217` (`MinorUnits(currency string) int` مثل `2` لـ `SAR/USD/EUR`، `0` لـ `JPY`، `3` لـ `BHD/KWD/OMR`).
   2. تعريف واجهة `ExchangeRateProvider`:
      - `ResolveRate(ctx context.Context, fromCurrency, toCurrency string, effectiveAt time.Time, source string) (ExchangeRateQuote, error)`
      - يشمل `ExchangeRateQuote`: `Rate decimal.Decimal`, `Source string`, `QuotedAt time.Time`.
   3. تنفيذ مزودات أساسية (`FixedSameCurrencyProvider` عند التطابق، ومزود جدولي/مخزن `StoredFXRateProvider` أو قراءة من `ufis` / جدول أسعار الصرف).
   4. فرض سياسة `Fail-Closed` إذا كان السعر صفراً أو سالباً أو غير متاح لتاريخ `EffectiveAt`.
5. **الاعتماديات:** `P8` (معتمدة).
6. **معايير القبول:**
   - [x] تغطية عملات ذات `0` و`2` و`3` خانات عشرية في اختبارات الوحدة.
   - [x] رفض أي سعر صرف غير صالح أو مفقود بصورة حتمية (`Fail-Closed`).
   - [x] نجاح `go test -race ./internal/contracts/... ./internal/mapping/...`.

---

## `P11-02` — تفعيل التحويل متعدد العملات وتوزيع فروق التقريب في `DerivedMultiMapper` والمطابقة

1. **المشكلة التي تحلها:** `DerivedMultiMapper` في [internal/mapping/derived.go](../../../internal/mapping/derived.go) يثبت `exchangeRate = 1` ولا يدعم التحويل إلى `FunctionalCurrency` أو معالجة فروق التقريب عند تقسيم المسودات (`1-to-N`).
2. **الهدف الذي تحققه:** تمكين `MapDerivedMany` من تحويل عملة الحدث إلى العملة الوظيفية، وضمان توازن كل `JournalDraft` بالعملتين، وتمرير بيانات الصرف للمحرك والمطابقة.
3. **نطاق المهمة:**
   - *داخل النطاق:* `internal/mapping/derived.go`، `internal/orchestration/ufis_processor.go`، `internal/reconciliation/reconciliation.go`، و`cmd/worker/main.go`.
   - *خارج النطاق:* تعديل المسار التوافقي القديم [internal/mapping/mapper.go](../../../internal/mapping/mapper.go).
4. **خطوات التنفيذ:**
   1. حقن `ExchangeRateProvider` في خدمة `DerivedMapper` في `internal/mapping/derived.go` (مع إبقاء سلوك `1:1` الافتراضي عند تطابق العملتين).
   2. حساب المبلغ الوظيفي لكل مسودة (`JournalDraft`) وتطبيق التقريب وفق `ISO 4217` للعملة الوظيفية، مع معالجة أي فرق تقريب (`Rounding Remainder`) بحيث يظل `Sum(Debit) == Sum(Credit)` دائماً.
   3. تمرير `TransactionCurrency` و`ExchangeRate` الفعليين في `gateway.EngineCommand`، وتوثيق `ExchangeRateSource` في مخرجات التنسيق.
   4. تحديث `internal/reconciliation/reconciliation.go` واختباراته للتحقق من توازن العملة والعملة الوظيفية وسعر الصرف عند المطابقة الثلاثية.
5. **الاعتماديات:** `P11-01`.
6. **معايير القبول:**
   - [x] نجاح سيناريو تحويل `USD -> SAR` وسيناريو `JPY -> BHD` (اختلاف الوحدات الصغرى) بتوازن تام في `JournalDraft`.
   - [x] عدم كسر أي اختبار قديم في `internal/mapping/mapper_test.go` أو `derived_test.go`.
   - [x] نجاح `go test -race ./internal/mapping/... ./internal/reconciliation/... ./internal/orchestration/...`.

## حالة التنفيذ واعتماديات التوازي

- الحالة النهائية: مكتملة ومتحقق منها في `2026-12-04`.
- نفذت `P11-01` أولاً لأنها توفر `ExchangeRateProvider` والـminor units. نفذت `P11-02` بعدها لأنها تعتمد على مزود الأسعار والتحويل والتوازن.
- المهام المتوازية الممكنة: اختبارات العقود والـFX وإضافة migration/store؛ اختبارات 1-to-N والمطابقة بعد تثبيت واجهة المزود؛ تحديث gateway والمزامنة مع الاختبارات يمكن أن يسير بالتوازي مع wiring العامل.
- التنفيذ النهائي التزم بالمسار المشتق UFIS فقط ولم يعدل mapper التوافقي القديم.
