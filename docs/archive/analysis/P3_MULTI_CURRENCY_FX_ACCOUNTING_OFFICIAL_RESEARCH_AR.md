# بحث مرجعي من المصادر الرسمية الموثوقة — الأولوية (3): دعم العملات المتعددة وأسعار الصرف (`Multi-Currency & FX`)

> [!NOTE]
> **وثيقة بحث مؤرشفة (منتهية):** هذا البحث التمهيدي أُنجز واستُخدم كمرجع لمرحلة التنفيذ المقابلة. الخطة المنفذة: [../../archive/plans/P11-multi-currency-fx-and-accounting.md](../plans/P11-multi-currency-and-fx-accounting.md)، ودليل الإغلاق: [../../ard/P11-completion-report.md](../../ard/P11-completion-report.md). للحالة الحالية المعتمدة راجع [../../CURRENT_PROJECT_STATUS.md](../../../CURRENT_PROJECT_STATUS.md).

- **تاريخ الإعداد:** 2026-12-03
- **الأولوية المستهدفة:** الأولوية رقم (3) في [POST_P8_EVALUATION_REVIEW_AR.md](./POST_P8_EVALUATION_REVIEW_AR.md)
- **الملفات المعنية في المشروع:**
  - [internal/mapping/derived.go](../../../internal/mapping/derived.go) (الأسطر 178–190)
  - [internal/mapping/mapper.go](../../../internal/mapping/mapper.go) (الأسطر 110–125)
  - [internal/contracts/money.go](../../../internal/contracts/money.go)

---

## 1. الخلاصة التنفيذية

ما زال كل من المسار القديم [mapper.go](../../../internal/mapping/mapper.go) والمسار الجديد المشتق [derived.go](../../../internal/mapping/derived.go) يفرضان قيداً صريحاً (`Fail-Closed`) يشترط أن تطابق العملة الوظيفية (`FunctionalCurrency`) عملة الحدث (`event.Currency`)، مع تثبيت سعر الصرف على `1` ورفض أي `ExchangeRateSource` غير فارغ. يمثل هذا القيد عائقاً أساسياً أمام الشركات متعددة العملات وقطاعات التجارة والتصنيع العابرة للعملات.

---

## 2. التأصيل من المصادر الرسمية الموثوقة

### 2.1 معيار المحاسبة الدولي `IAS 21` (*The Effects of Changes in Foreign Exchange Rates*)

- **العملة الوظيفية (`Functional Currency`, IAS 21.8–9):** هي عملة البيئة الاقتصادية الأساسية التي تعمل فيها المنشأة. وأي معاملة مقوّمة بعملة غير العملة الوظيفية تُعد **معاملة بعملة أجنبية (`Foreign Currency Transaction`)**.
- **الاعتراف الأولي (`Initial Recognition`, IAS 21.21–22):** يجب تسجيل المعاملة بعملة أجنبية عند الاعتراف الأولي بالعملة الوظيفية عبر تطبيق **سعر الصرف الفوري (`Spot Exchange Rate`)** بين العملة الوظيفية والعملة الأجنبية **في تاريخ المعاملة (`Transaction Date`)** (أي `EffectiveAt` في عقودنا).
- **السعر التقريبي (`Average Rate`, IAS 21.22):** يجيز المعيار استخدام متوسط سعر فترة (أسبوع/شهر) لأسباب عملية إذا لم تتقلب أسعار الصرف بشكل جوهري.
- **فروق العملة (`Exchange Differences`, IAS 21.28):** عند تسوية بنود نقدية لاحقاً بسعر مختلف عن سعر الاعتراف الأولي، تنشأ فروق عملة تُثبت في الأرباح أو الخسائر عبر حدث تسوية لاحق مستقل، لا عبر تعديل القيد الأولي التاريخي.

### 2.2 معيار `ISO 4217` (*Codes for the representation of currencies*)

- يحدد رموز العملات الثلاثية (مثل `SAR`, `USD`, `EUR`, `JPY`, `BHD`) و**الوحدات الصغرى (`Minor Units`)** لكل عملة:
  - عملات بخانتين عشريتين (`2`): مثل `SAR`, `USD`, `EUR`.
  - عملات بلا خانات عشرية (`0`): مثل `JPY`.
  - عملات بثلاث خانات عشرية (`3`): مثل `BHD`, `KWD`, `OMR`.
- عند تحويل مبلغ من عملة المعاملة إلى العملة الوظيفية (`FunctionalAmount = TransactionAmount * ExchangeRate`)، يجب تقريب النتيجة وفق **الوحدة الصغرى للعملة الوظيفية** في `ISO 4217` مع الحفاظ على دقة سعر الصرف نفسه دون تقريب مبكر.

### 2.3 حتمية التوازن وفروق التقريب (`Rounding & Balancing Invariants`)

- في القيود متعددة الأسطر (مثل قيد يشمل إيراداً وضريبة وخصماً أو قيوداً مقسّمة بنسب `AmountRatio`)، قد يؤدي ضرب كل بند بسعر الصرف ثم تقريبه منفرداً إلى فرق بمقدار وحدة صغرى واحدة (`0.01`) بين إجمالي المدين وإجمالي الدائن في العملة الوظيفية.
- المعالجة المعيارية في الأنظمة المحاسبية:
  1. حساب الإجمالي بالعملة الوظيفية وتوزيعه مع **تخصيص فرق التقريب (`Rounding Remainder`)** على أكبر بند أو على حساب مخصص لفروق التقريب (`FX Rounding Account`)، بحيث يظل كل `JournalDraft` متوازناً تماماً (`Sum(Debit) == Sum(Credit)`) بالعملتين معاً (عملة المعاملة والعملة الوظيفية).
  2. حفظ كل من: `TransactionCurrency`، `TransactionAmount`، `FunctionalCurrency`، `ExchangeRate`، `ExchangeRateSource`، و`RateTimestamp` في سجل الإثبات (`Provenance`) لضمان قابلية التدقيق وإعادة الفحص التاريخي.

---

## 3. التعديلات المطلوبة في `accountant_integration`

1. **منفذ `ExchangeRateProvider`:**
   - تعريف واجهة نقية تستقبل `(fromCurrency, toCurrency, effectiveAt, source)` وتُرجع `(rate decimal.Decimal, rateTime time.Time, err error)`، بحيث يدعم `source` المصادر الموثوقة (مثل `FIXED_1_TO_1`، أو `CENTRAL_BANK_SPOT`، أو `EVENT_SUPPLIED` ضمن سياسة معتمدة).
2. **تحديث `internal/mapping/derived.go`:**
   - إزالة القيد الصارم `if functionalCurrency != event.Currency` عند توفر `ExchangeRateProvider` صالح، مع الإبقاء على `Fail-Closed` إذا تعذر الحصول على سعر صرف موثوق في `EffectiveAt`.
   - تمرير `TransactionCurrency` و`ExchangeRate` الفعليين إلى `gateway.EngineCommand` مع التحقق من التوازن بالعملة الوظيفية وفق `ISO 4217`.
3. **دعم `Reconciliation` (`internal/reconciliation`):**
   - مقارنة المبلغ والعملة وسعر الصرف عند المطابقة الثلاثية للتأكد من تطابق الأثر المحاسبي في `accountant_engine`.

---

## 4. المراجع الرسمية المعتمدة

1. **IFRS Foundation — IAS 21** (*The Effects of Changes in Foreign Exchange Rates*, Paragraphs 8–9, 21–22, 28).
2. **ISO 4217** (*Currency Codes & Minor Unit Precision*).
3. **XBRL International / IFRS Taxonomy** — *Monetary Item & Functional Currency Representation*.
