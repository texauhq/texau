package data

// Closed allowlists for the enum-typed node values that the template clone SQL
// generator interpolates as literals. They mirror the ColumnType, DataType,
// DataSemanticType and HttpMethod enums in db/migrations/0001_baseline.sql.

// validColumnTypes mirrors the "ColumnType" enum.
var validColumnTypes = map[string]bool{
	"static": true, "processor": true, "derived": true, "datasource": true, "response_data": true, "out": true,
}

// validDataTypes mirrors the "DataType" enum.
var validDataTypes = map[string]bool{
	"text": true, "number": true, "boolean": true, "date": true, "json": true,
}

// validWebhookMethods mirrors the "HttpMethod" enum.
var validWebhookMethods = map[string]bool{
	"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true,
}

// validDataSemanticTypes mirrors the "DataSemanticType" enum.
var validDataSemanticTypes = map[string]bool{
	"id": true, "uuid": true, "externalId": true, "firstName": true, "lastName": true, "fullName": true,
	"middleName": true, "namePrefix": true, "nameSuffix": true, "email": true, "workEmail": true, "personalEmail": true,
	"phone": true, "mobilePhone": true, "workPhone": true, "officePhone": true, "homePhone": true, "phoneExtension": true,
	"jobTitle": true, "jobLevel": true, "department": true, "seniorityLevel": true, "employmentStatus": true,
	"yearsExperience": true, "startDate": true, "educationLevel": true, "university": true, "degree": true,
	"fieldOfStudy": true, "graduationYear": true, "certifications": true, "linkedinProfileUrl": true, "linkedinHandle": true,
	"twitterUrl": true, "twitterHandle": true, "facebookUrl": true, "facebookHandle": true, "instagramUrl": true,
	"instagramHandle": true, "githubUrl": true, "githubUsername": true, "youtubeUrl": true, "youtubeChannelUrl": true,
	"tiktokUrl": true, "mediumUrl": true, "personalWebsite": true, "companyName": true, "companyDomain": true,
	"companyWebsite": true, "companyLinkedinUrl": true, "companyDescription": true, "companyTagline": true,
	"stockTicker": true, "dunsNumber": true, "einTaxId": true, "vatNumber": true, "companyRegistrationNumber": true,
	"crunchbaseUrl": true, "employeeCount": true, "employeeRange": true, "annualRevenue": true, "revenueRange": true,
	"companyIndustry": true, "industryVertical": true, "naicsCode": true, "sicCode": true, "gicsCode": true,
	"businessModel": true, "companyType": true, "fundingStage": true, "fundingAmount": true, "lastFundingDate": true,
	"totalFunding": true, "investorNames": true, "yearFounded": true, "companyFoundedYear": true, "numberOfLocations": true,
	"headquartersLocation": true, "technologiesUsed": true, "streetAddress": true, "addressLine1": true,
	"addressLine2": true, "city": true, "stateProvince": true, "postalCode": true, "continent": true, "country": true,
	"countryCode": true, "region": true, "metroArea": true, "timezone": true, "latitude": true, "longitude": true,
	"leadScore": true, "leadGrade": true, "leadStatus": true, "lifecycleStage": true, "fitScore": true, "engagementScore": true,
	"intentScore": true, "priorityLevel": true, "dealStage": true, "dealValue": true, "contractValue": true,
	"marketCap": true, "annualContractValue": true, "monthlyRecurringRevenue": true, "annualRecurringRevenue": true,
	"lifetimeValue": true, "paymentStatus": true, "subscriptionTier": true, "tags": true, "personaTag": true,
	"accountTier": true, "segment": true, "category": true, "productInterest": true, "useCase": true, "painPoints": true,
	"buyingStage": true, "date": true, "datetime": true, "timestamp": true, "dateCreated": true, "dateModified": true,
	"dateContacted": true, "dateConverted": true, "contractStartDate": true, "contractEndDate": true, "renewalDate": true,
	"birthday": true, "anniversaryDate": true, "lastActivityDate": true, "nextFollowUpDate": true, "gdprConsent": true,
	"marketingConsent": true, "emailOptIn": true, "smsOptIn": true, "doNotContact": true, "unsubscribed": true,
	"bounceStatus": true, "emailDeliverabilityStatus": true, "dataSource": true, "dataQualityScore": true,
	"count": true, "percentage": true, "currency": true, "number": true, "decimal": true, "boolean": true,
	"rating": true, "npsScore": true, "csatScore": true, "text": true, "description": true, "notes": true,
	"bio": true, "summary": true, "comment": true, "messageBody": true, "htmlContent": true, "markdownContent": true,
	"jsonData": true, "xmlData": true, "csvData": true, "url": true, "imageUrl": true, "videoUrl": true,
	"documentUrl": true, "fileUrl": true, "avatarUrl": true, "logoUrl": true, "ipAddress": true, "userAgent": true,
	"referrerUrl": true, "utmSource": true, "utmMedium": true, "utmCampaign": true, "utmTerm": true, "utmContent": true,
}

// validDataTypeAliases are the alternative spellings normalizeDataType maps onto the
// "DataType" enum. Templates may use either these or the enum values themselves.
var validDataTypeAliases = map[string]bool{
	"string": true, "integer": true, "int": true, "float": true, "decimal": true,
	"datetime": true, "timestamp": true, "bool": true, "object": true, "array": true,
}
