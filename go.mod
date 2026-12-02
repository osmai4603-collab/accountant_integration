module github.com/osmai4603-collab/accountant_integration

go 1.26.0

require (
	github.com/google/uuid v1.6.0
	github.com/osmai4603-collab/accounting_engine v0.0.0
	github.com/shopspring/decimal v1.6.0
)

require golang.org/x/text v0.43.0 // indirect

replace github.com/osmai4603-collab/accounting_engine => ../accountant_engine
