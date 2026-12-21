// Mock data for settings pages
// This will be replaced with real API calls during backend integration

export interface ApiKey {
  id: string;
  name: string;
  key: string;
  lastUsed: string;
  status: "active" | "inactive" | "expired";
  permissions: string[];
  iconColor: string;
}

export interface Platform {
  name: string;
  calls: number;
  icon: string;
  color: string;
}

export interface Member {
  name: string;
  credits: number;
  avatar: string;
}

export interface Invoice {
  id: string;
  name: string;
  date: string;
  amount: string;
  status: "Paid" | "Pending" | "Failed";
}

export interface Activity {
  id: string;
  avatar: string;
  description: string;
  time: string;
  avatarColor: string;
}

export interface ActivityGroup {
  date: string;
  activities: Activity[];
}

export interface PricingPlan {
  id: string;
  name: string;
  price: number;
  description: string;
  features: string[];
  color: string;
  buttonText: string;
  buttonVariant: "default" | "outline" | "secondary" | "destructive";
  isCurrent: boolean;
}

export interface CreditUsage {
  id: string;
  credits: number;
  runType: "Manual" | "Scheduled";
  user: string;
  tableName: string;
  timestamp: string;
}

export interface CurrentPlan {
  name: string;
  description: string;
  price: number;
  billingCycle: "monthly" | "yearly";
}

// API Keys mock data
export const MOCK_API_KEYS: ApiKey[] = [
  {
    id: "1",
    name: "Demo Key",
    key: "9f8b7c6d-1234-4abc-9876-abcdef123456",
    lastUsed: "2024-03-15T10:30:00Z",
    status: "active",
    permissions: ["read", "write"],
    iconColor: "bg-success",
  },
  {
    id: "2",
    name: "Test Key",
    key: "sk-test-abcdef1234567890...",
    lastUsed: "2024-03-14T16:45:00Z",
    status: "active",
    permissions: ["read"],
    iconColor: "bg-pink-500",
  },
  {
    id: "3",
    name: "Dummy Key",
    key: "sk-dummy-1234567890abcdef...",
    lastUsed: "2024-03-13T14:20:00Z",
    status: "active",
    permissions: ["read"],
    iconColor: "bg-primary",
  },
  {
    id: "4",
    name: "Sandbox API Key",
    key: "sk-sandbox-abcdef1234567890...",
    lastUsed: "2024-03-12T09:15:00Z",
    status: "active",
    permissions: ["read", "write"],
    iconColor: "bg-warning",
  },
  {
    id: "5",
    name: "Placeholder Key",
    key: "sk-placeholder-1234567890abcdef...",
    lastUsed: "2024-03-11T11:30:00Z",
    status: "active",
    permissions: ["read"],
    iconColor: "bg-primary",
  },
];

// Billing mock data
export const MOCK_OVERVIEW_DATA = {
  seats: { used: 0, total: 10 },
  credits: { used: 45780, total: 100000 },
  apiCalls: { used: 45780, total: 100000 },
};

export const MOCK_TOP_PLATFORMS: Platform[] = [
  // { name: "Lookup", calls: 3258, icon: "S", color: "bg-primary" },
  // { name: "Hunter", calls: 1024, icon: "H", color: "bg-warning" },
  // { name: "Verifier", calls: 512, icon: "D", color: "bg-teal-500" },
  // { name: "Truemail", calls: 256, icon: "T", color: "bg-success" },
  // { name: "Zapier", calls: 142, icon: "⚙", color: "bg-warning" },
  // { name: "Hyperise", calls: 120, icon: "H", color: "bg-success" },
  // { name: "Keap", calls: 56, icon: "K", color: "bg-success" },
];

export const MOCK_ACTIVE_MEMBERS: Member[] = [
   { name: "John Doe", credits: 8900, avatar: "JD" },
  // { name: "Jane Doe", credits: 6320, avatar: "JD" },
  // { name: "Michelle Smith", credits: 2450, avatar: "MS" },
  // { name: "Emily Davis", credits: 980, avatar: "ED" },
  // { name: "Chris Johnson", credits: 415, avatar: "CJ" },
  // { name: "David Wilson", credits: 125, avatar: "DW" },
  // { name: "Anna Kim", credits: 72, avatar: "AK" },
];

export const MOCK_INVOICE_HISTORY: Invoice[] = Array.from({ length: 12 }, (_, i) => {
  const id = (i + 1).toString();
  const invoiceNum = 1000 + i * 2 + 1;
  const months = [
    { name: "Jan", days: 31 },
    { name: "Feb", days: 28 },
    { name: "Mar", days: 31 },
    { name: "Apr", days: 30 },
    { name: "May", days: 31 },
  ];
  const monthIdx = i % months.length;
  const month = months[monthIdx].name;
  const day = String(1 + ((i * 7) % months[monthIdx].days)).padStart(2, "0");
  const year = 2025;
  const date = `${month} ${day}, ${year}`;
  const amounts = ["$49.00", "$56.00", "$63.00", "$52.00", "$59.00", "$54.00", "$69.00", "$53.50"];
  const amount = amounts[i % amounts.length];
  return {
    id,
    name: `Invoice #${invoiceNum}`,
    date,
    amount,
    status: "Paid" as const,
  };
});

export const MOCK_PRICING_PLANS: PricingPlan[] = [
  {
    id: "Free",
    name: "free",
    price: 0,
    description: "For startups and small teams automating simple workflows.",
    features: [
      "10,000 API calls per month",
      "25 integration credits",
      "3 user seats",
      "Email support (48hr response)",
      "Access to core automation templates",
      "Single workspace",
      "Basic reporting dashboard",
      "Community forum access",
      "Data export (CSV only)",
      "30-day activity log",
      "Basic permissions",
    ],
    color: "bg-success/10 text-success",
    buttonText: "Current Plan",
    buttonVariant: "outline",
    isCurrent: true,
  },
  {
    id: "plan_x",
    name: "plan_x",
    price: 5,
    description: "This shows monthly but we would have like on top the changing of monthly and yearly plans",
    features: [
      "100,000 API calls per month",
      "250 integration credits",
      "10 user seats",
      "Priority email support (24hr response)",
      "Access to all automation templates",
      "Multiple workspaces (up to 3)",
      "Advanced analytics",
      "Community forum + live Q&A sessions",
      "Data export (CSV + JSON)",
      "90-day activity log",
      "Advanced permissions",
    ],
    color: "bg-accent text-primary",
    buttonText: "Upgrade to Scale",
    buttonVariant: "default",
    isCurrent: false,
  },
  {
    id: "plan_y",
    name: "Plan Y",
    price: 10,
    description: "This shows monthly but we would have like on top the changing of monthly and yearly plans",
    features: [
      "1M+ API calls / month",
      "Unlimited integration credits",
      "Unlimited seats",
      "Dedicated account manager",
      "Custom workflows",
      "Unlimited workspaces",
      "Real-time reporting",
      "Private support channel",
      "Full data export",
      "1-year activity log",
      "Custom roles & SSO",
    ],
    color: "bg-warning/10 text-warning",
    buttonText: "Upgrade to Enterprise",
    buttonVariant: "default",
    isCurrent: false,
  },
];

// Current Plan mock data
export const MOCK_CURRENT_PLAN: CurrentPlan = {
  name: "Starter Plan",
  description: "For startups and small teams automating simple workflows.",
  price: 49.00,
  billingCycle: "monthly",
};

// Credit Usage mock data
export const MOCK_CREDIT_USAGE: CreditUsage[] = [
  {
    id: "1",
    credits: 25,
    runType: "Manual",
    user: "John Doe",
    tableName: "LinkedIn Profile Scraper",
    timestamp: "2025-01-05T10:30:00Z",
  },
  {
    id: "2",
    credits: 50,
    runType: "Scheduled",
    user: "Jane Smith",
    tableName: "Email Finder",
    timestamp: "2025-01-05T09:15:00Z",
  },
  {
    id: "3",
    credits: 15,
    runType: "Manual",
    user: "Mike Johnson",
    tableName: "Company Enrichment",
    timestamp: "2025-01-04T16:45:00Z",
  },
  {
    id: "4",
    credits: 100,
    runType: "Scheduled",
    user: "Sarah Wilson",
    tableName: "Lead Generation",
    timestamp: "2025-01-04T14:20:00Z",
  },
  {
    id: "5",
    credits: 30,
    runType: "Manual",
    user: "John Doe",
    tableName: "Twitter Followers",
    timestamp: "2025-01-04T11:00:00Z",
  },
  {
    id: "6",
    credits: 75,
    runType: "Scheduled",
    user: "Emily Davis",
    tableName: "Email Verification",
    timestamp: "2025-01-03T18:30:00Z",
  },
  {
    id: "7",
    credits: 20,
    runType: "Manual",
    user: "Chris Lee",
    tableName: "Contact Finder",
    timestamp: "2025-01-03T15:45:00Z",
  },
  {
    id: "8",
    credits: 45,
    runType: "Scheduled",
    user: "Jane Smith",
    tableName: "Sales Navigator Search",
    timestamp: "2025-01-03T12:00:00Z",
  },
  {
    id: "9",
    credits: 60,
    runType: "Manual",
    user: "Mike Johnson",
    tableName: "Website Scraper",
    timestamp: "2025-01-02T17:15:00Z",
  },
  {
    id: "10",
    credits: 35,
    runType: "Scheduled",
    user: "Sarah Wilson",
    tableName: "LinkedIn Company Scraper",
    timestamp: "2025-01-02T10:30:00Z",
  },
];

// Activities mock data
export const MOCK_ACTIVITIES_BY_DATE: ActivityGroup[] = [
  {
    date: "Today",
    activities: [
      {
        id: "1",
        avatar: "JD",
        description: "John Doe has been assigned an Admin seat",
        time: "10:00 am",
        avatarColor: "bg-primary",
      },
      {
        id: "2",
        avatar: "H",
        description: "Jane Doe used 3 API call credits for Hunter.",
        time: "9:30 am",
        avatarColor: "bg-warning",
      },
      {
        id: "3",
        avatar: "MS",
        description: "Michael Smith has been removed from a Standard seat.",
        time: "9:00 am",
        avatarColor: "bg-muted-foreground",
      },
    ],
  },
  {
    date: "September 11, Thursday",
    activities: [
      {
        id: "4",
        avatar: "d",
        description: "Emily Davis consumed 50 email-sending credits.",
        time: "2:15 pm",
        avatarColor: "bg-teal-500",
      },
      {
        id: "5",
        avatar: "CJ",
        description: "Chris Johnson used 7 API call credits for Data Enrichment.",
        time: "1:45 pm",
        avatarColor: "bg-success",
      },
      {
        id: "6",
        avatar: "SL",
        description: "Sarah Lee has been assigned a Standard seat.",
        time: "11:20 am",
        avatarColor: "bg-primary",
      },
      {
        id: "7",
        avatar: "DW",
        description: "David Wilson used 120 credits for Report Generation.",
        time: "10:30 am",
        avatarColor: "bg-primary",
      },
      {
        id: "8",
        avatar: "AK",
        description: "Anna Kim consumed 2 API call credits for Lead Scoring.",
        time: "9:15 am",
        avatarColor: "bg-pink-500",
      },
    ],
  },
  {
    date: "September 10, Wednesday",
    activities: [
      {
        id: "9",
        avatar: "RB",
        description: "Robert Brown's seat was upgraded from Standard to Admin.",
        time: "4:30 pm",
        avatarColor: "bg-primary",
      },
      {
        id: "10",
        avatar: "O",
        description: "Olivia Martinez used 15 API call credits for CRM Sync.",
        time: "3:20 pm",
        avatarColor: "bg-primary",
      },
      {
        id: "11",
        avatar: "EW",
        description: "Ethan Walker has been assigned a Standard seat.",
        time: "2:00 pm",
        avatarColor: "bg-success",
      },
      {
        id: "12",
        avatar: "S",
        description: "Sophia Turner used 5 API call credits for Email Validation.",
        time: "1:30 pm",
        avatarColor: "bg-primary",
      },
      {
        id: "13",
        avatar: "DH",
        description: "Daniel Harris consumed 30 credits for Workflow Automation.",
        time: "12:45 pm",
        avatarColor: "bg-destructive",
      },
    ],
  },
  {
    date: "September 9, Tuesday",
    activities: [
      {
        id: "14",
        avatar: "LT",
        description: "Lisa Thompson used 25 API call credits for Data Export.",
        time: "5:00 pm",
        avatarColor: "bg-cyan-500",
      },
      {
        id: "15",
        avatar: "MR",
        description: "Mark Rodriguez has been assigned a Standard seat.",
        time: "3:30 pm",
        avatarColor: "bg-warning",
      },
      {
        id: "16",
        avatar: "JW",
        description: "Jennifer White consumed 8 credits for Lead Generation.",
        time: "2:15 pm",
        avatarColor: "bg-emerald-500",
      },
    ],
  },
];
