# تفاصيل المرحلة `P6` — محرك الاشتقاق (`0 / 1 / N`) وقواعد الاعتراف المالية

- **المرجع الرئيسي:** [ufis_impl_plan.md](./ufis_impl_plan.md)
- **هدف المرحلة:** بناء محرك اشتقاق الأحداث المالية (`internal/derivation`)، ومحرك القواعد المالية (`internal/rules`) المفصول عن `Mapping`، وتحديث `internal/mapping` و`internal/orchestration` لدعم `0 / 1 / N` وسياسة الترحيل الجزئي (`ADQ-07`) مع الحفاظ على التوافق للخلف.
- **الاعتماد على المرحلة السابقة:** لا تبدأ أي مهمة في `P6` قبل اعتماد المرحلة `P5` رسمياً.

---

## `P6-01` — بناء مكون اشتقاق الأحداث المالية (`internal/derivation`) لنمط `0 / 1 / N`

1. **المشكلة التي تحلها:** النظام الحالي يمرر `EconomicEvent` مباشرة كحدث واحد، ولا توجد طبقة تشتق من الحدث التشغيلي `0` أو `1` أو `N` أحداث مالية مستقلة.
2. **الهدف الذي تحققه:** إنشاء حزمة `internal/derivation` تحوّل الحدث التشغيلي المطبّع والمتحقق منه إلى قائمة حتمية (`0..N`) من `DerivedFinancialEvent` مع تثبيت الأنساب ومفاتيح عدم التكرار الفرعية.
3. **نطاق المهمة:**
   - *داخل النطاق:* `internal/derivation/*` و`internal/persistence/postgres/derivation_store.go`.
   - *خارج النطاق:* تقييم شروط الاعتراف المحاسبي المعقدة (مسؤولية `P6-02`) أو تحديد الحسابات (`P6-03`) أو تعديل `internal/contracts`.
4. **خطوات التنفيذ:**
   1. تعريف واجهة `Deriver` التي تستقبل `EconomicEvent` والسياق وتُرجع `DerivationResult` يحوي `Events []DerivedFinancialEvent` **و** `Decision DerivationDecision` (قد تكون `Events` فارغة لحالة `0` مع قرار `NO_FINANCIAL_IMPACT` موثّق)، بدلاً من إرجاع شريحة فقط.
   2. توليد `SubIdempotencyKey` حتمياً من الهوية الدلالية (`FinancialEventCode` + `SourceLineKey` + `SemanticTargetKey` + `BusinessDiscriminator`) وليس من `DerivedSeq`، وتثبيت `KnowledgeReleaseID` والإصدارات الخمسة.
   3. رفض أي تصادم في المفتاح الدلالي بين مشتقين من الحدث نفسه بخطأ صريح (`ErrDerivationIdentityCollision`) بدلاً من إضافة رقم تسلسلي.
   4. تنفيذ `DerivationStore` لحفظ الأحداث المشتقة وقرارات الاشتقاق ذرياً في `derived_financial_events` و`derivation_decisions`.
   5. كتابة اختبارات وحدة لسيناريوهات `0` (مثل فاتورة أولية)، و`1`، و`N` (فاتورة بيع متعددة الآثار)، مع اختبار ثبات الهوية عند تغيّر ترتيب القائمة.
5. **الاعتماديات:** `P5` (معتمدة).
6. **معايير القبول:**
   - [ ] إثبات حتمية الاشتقاق: نفس المدخلات تعطي نفس القائمة والمفاتيح الدلالية في كل تشغيل، مستقلةً عن ترتيب الاشتقاق.
   - [ ] نجاح اختبارات الوحدة وحفظ `derived_financial_events` بدون تكرار عند إعادة التشغيل.
   - [ ] رفض تصادم المفاتيح الدلالية صراحةً، وعدم وجود مسار يضيف `DerivedSeq` لتفادي التصادم.
   - [ ] إثبات أن حالة `0` تُرجع قراراً موثّقاً (`DerivationDecision`) وليست مجرد شريحة فارغة بلا سبب.

- **ملاحظة التوازي:** متوازية ضمن المجموعة `U-A` مع `P6-02`؛ تملك `P6-01` فقط `internal/derivation/*` و`derivation_store.go` وتقرأ `internal/contracts` دون تعديله.

---

## `P6-02` — بناء محرك القواعد المالية (`internal/rules`) المفصول عن `Mapping`

1. **المشكلة التي تحلها:** لا توجد طبقة مستقلة تقرر «متى وهل يجوز» الاعتراف بالحدث المالي أو قياسه قبل توجيهه إلى الحسابات.
2. **الهدف الذي تحققه:** إنشاء حزمة `internal/rules` لتقييم قواعد الأهلية والاعتراف والقياس (`Recognition & Measurement Rules`) استناداً إلى `Financial Rules Dictionary` المؤرخ.
3. **نطاق المهمة:**
   - *داخل النطاق:* `internal/rules/*` و`internal/persistence/postgres/rules_store.go`.
   - *خارج النطاق:* تحديد أرقام الحسابات المحاسبية أو الأبعاد (`internal/mapping`) أو الاتصال بـ `accountant_engine`.
4. **خطوات التنفيذ:**
   1. تعريف واجهة `Evaluator` التي تفحص `DerivedFinancialEvent` مقابل القاعدة السارية في `EffectiveAt` وتعيد قراراً صريحاً: `ELIGIBLE` (مؤهل للترحيل مع المبلغ المقاس)، أو `DEFERRED` (مؤجل)، أو `NOT_APPLICABLE` (لا أثر مالي) مع `ReasonCode`.
   2. تطبيق `RulesStore` لجلب القواعد المؤرخة وتثبيت نسخة القاعدة (`RuleID`, `RuleVersion`) و`KnowledgeReleaseID` ضمن النتيجة.
   3. إنتاج وحفظ `DerivationDecision` لكل حالة `NOT_APPLICABLE` / `NO_FINANCIAL_IMPACT` يثبت القاعدة والسبب والإصدار، وإلزامه قبل اعتماد الحالة على الحدث الأب.
   4. كتابة اختبارات وحدة تغطي حالات القبول والرفض/التأجيل وعدم وجود قاعدة (`Fail-Fast`) وعدم جواز `NO_FINANCIAL_IMPACT` بلا قرار موثّق.
5. **الاعتماديات:** `P5` (معتمدة).
6. **معايير القبول:**
   - [ ] إثبات عدم احتواء `internal/rules` على أي معرفات حسابات محاسبية (`AccountID`) أو منطق `JournalDraft`.
   - [ ] نجاح اختبارات الوحدة لتقييم القواعد المؤرخة وتثبيت نسختها وحزمة إصدارها.
   - [ ] إثبات أن كل `NOT_APPLICABLE` يحمل `ReasonCode` و`RuleID/RuleVersion` و`KnowledgeReleaseID`.

- **ملاحظة التوازي:** متوازية ضمن المجموعة `U-A` مع `P6-01`؛ تملك `P6-02` فقط `internal/rules/*` و`rules_store.go` وتقرأ `internal/contracts` دون تعديله.

---

## `P6-03` — تحديث `internal/mapping` لفصل التوجيه المحاسبي ودعم الأحداث المشتقة

1. **المشكلة التي تحلها:** [mapper.go](../../internal/mapping/mapper.go) يخلط حالياً بين استلام `EconomicEvent` مباشرة وبين تحديد الحسابات (`saleMappingRules`) بنمط `1-to-1` فقط.
2. **الهدف الذي تحققه:** ترقية `internal/mapping` ليقبل `DerivedFinancialEvent` المؤهل من `internal/rules` ويحوّله إلى `JournalDraft` عبر `Accounting Mapping Dictionary` المؤرخ، مع الإبقاء على التوافق للخلف لمسار `P2`.
3. **نطاق المهمة:**
   - *داخل النطاق:* `internal/mapping/*` و`internal/persistence/postgres/mapping_store.go`.
   - *خارج النطاق:* تعديل `internal/rules/*` أو `internal/engine/gateway/*`.
4. **خطوات التنفيذ:**
   1. إضافة مسار `MapDerived(ctx, tenant, derivedEvent, ruleDecision, route)` لبناء `EngineCommand` (`JournalDraft`) من الحدث المالي المشتق المؤهل.
   2. الإبقاء على `Map(...)` الحالي كمسار متوافق للخلف (وفق قرار `ADQ-04`) دون كسر اختبارات `mapper_test.go`.
   3. تثبيت `(MappingID, MappingVersion)` مع `(RuleID, RuleVersion)` و`KnowledgeReleaseID` في المخرجات.
   4. عدم افتراض `1-to-1`: يجب أن تدعم الواجهة `1-to-0` (حدث مؤهل لكن مؤجل/غير قابل للترحيل حالياً)، و`1-to-1`، و`1-to-N` (تقسيم قيد واحد إلى عدة قيود مشروعة)، مع رفض الترحيل إذا لم توجد خريطة سارية (`Fail-Closed`).
   5. منع `Mapping` من إعادة تقييم الأهلية أو تعديل قرار `Rules`؛ دوره توجيه محاسبي فقط.
5. **الاعتماديات:** `P6-01`، `P6-02`.
6. **معايير القبول:**
   - [ ] نجاح تحويل `N` أحداث مالية مشتقة إلى `N` أوامر `JournalDraft` متوازنة مستقلة، ودعم الحالة `1-to-0` دون إنشاء قيد.
   - [ ] اجتياز اختبارات `internal/mapping/...` القديمة والجديدة دون انحدار.
   - [ ] إثبات أن `Mapping` لا يغيّر قرار `Rules` ولا يعتمد على `DerivedSeq` في بناء القيد.

---

## `P6-04` — ربط `internal/orchestration` بدورة حياة `0 / 1 / N`

1. **المشكلة التي تحلها:** `Processor` في `internal/orchestration` يعالج كل `Inbox Event` كقيد واحد مباشر عبر `Mapper` ثم `EngineGateway`.
2. **الهدف الذي تحققه:** تحديث تدفق المعالجة في `internal/orchestration` ليقود: `Normalization -> Validation -> Derivation (0/1/N) -> Rules Evaluation -> Mapping -> EngineGateway`، مع إدارة حالة الحدث الأب والأحداث المشتقة دون كسر `DLQ` أو `Outbox` من `P4`.
3. **نطاق المهمة:**
   - *داخل النطاق:* `internal/orchestration/*`، `cmd/worker/main.go`.
   - *خارج النطاق:* تغيير سياسات `Retry / DLQ` في `internal/reliability/*` (إلا بتنسيق موثق إذا لزم حدث مشتق).
4. **خطوات التنفيذ:**
   1. عند اشتقاق `0` أحداث (أو كون جميع المشتقات `NOT_APPLICABLE`): حفظ `DerivationDecision` أولاً، ثم انتقال الحدث الأب إلى `NO_FINANCIAL_IMPACT` وإصدار إشعار `Outbox` مناسب.
   2. عند اشتقاق `1..N` أحداث: تتبع حالة كل حدث مشتق (`DerivedEventStatus`) وإرساله عبر `EngineGateway` بمفتاح عدم التكرار الفرعي الدلالي، وتحديث حالة الأب بعد حسم جميع المشتقات.
   3. تطبيق سياسة `ADQ-07` حرفياً: إمّا مجموعة ترحيل ذرية مع تعويض/عكس عند الفشل، أو ترحيل جزئي مضبوط يبقي الأب في `PARTIALLY_POSTED` مع استكمال لاحق؛ ويُمنع إعلان `POSTED` للأب طالما يوجد مشتق مؤهل غير محسوم.
   4. ضمان أن إعادة التشغيل (`Replay`) لا تعيد إرسال مشتق سبق ترحيله، وأن تحديث حالة الأب ذري مع حالة المشتقات.
   5. ربط التبعيات الجديدة في `cmd/worker/main.go` وكتابة اختبارات وحدة وتدفق في `processor_test.go`.
5. **الاعتماديات:** `P6-01`، `P6-02`، `P6-03`.
6. **معايير القبول:**
   - [ ] إثبات معالجة الحالات الثلاث (`0`، `1`، `N`) عبر `Processor` مع عدم إرسال أي قيد للمحرك في حالة `0`.
   - [ ] تطابق سلوك الأب والمشتقات مع `ADQ-07`، وعدم وجود مسار يعلن اكتمال الأب مع مشتق مؤهل غير محسوم.
   - [ ] نجاح كامل `go test ./internal/orchestration/...` دون كسر سيناريوهات `P2/P4`.
   - [ ] إثبات عدم التكرار عند إعادة التشغيل الجزئي.
