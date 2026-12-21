import React, { useState } from 'react';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@repo/design-system/components/ui/card';
import { Button } from '@repo/design-system/components/ui/button';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Progress } from '@repo/design-system/components/ui/progress';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@repo/design-system/components/ui/tabs';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@repo/design-system/components/ui/select';
import { Separator } from '@repo/design-system/components/ui/separator';
import { CopyButton } from '@repo/design-system/components/ui/CopyButton';
import {
    BarChart3,
    TrendingUp,
    TrendingDown,
    Zap,
    DollarSign,
    Activity,
    Users,
    Calendar,
    AlertTriangle,
    CheckCircle,
    Clock,
    Target,
    PieChart,
    LineChart,
    Database,
    Bot,
    Mail,
    Search,
    Building,
    Globe,
    CreditCard,
    Settings,
    Download,
    Filter,
    Sparkles,
    XCircle
} from 'lucide-react';

interface UsageData {
    integration: string;
    icon: React.ElementType;
    category: string;
    thisMonth: number;
    lastMonth: number;
    cost: number;
    limit: number;
    successRate: number;
    avgResponseTime: number;
}

interface UserUsage {
    user: string;
    email: string;
    credits: number;
    cost: number;
    lastActivity: string;
    topIntegration: string;
}

interface DailyUsage {
    date: string;
    credits: number;
    cost: number;
    apiCalls: number;
}

export function UsageDashboard() {
    const [timeRange, setTimeRange] = useState('30d');
    const [selectedMetric, setSelectedMetric] = useState('credits');

    const usageData: UsageData[] = [
        {
            integration: 'Hunter.io',
            icon: Search,
            category: 'Enrichment',
            thisMonth: 1240,
            lastMonth: 980,
            cost: 62.00,
            limit: 5000,
            successRate: 87,
            avgResponseTime: 1.2
        },
        {
            integration: 'OpenAI GPT-4',
            icon: Bot,
            category: 'AI',
            thisMonth: 45000,
            lastMonth: 32000,
            cost: 135.00,
            limit: 100000,
            successRate: 98,
            avgResponseTime: 2.8
        },
        {
            integration: 'Apollo.io',
            icon: Globe,
            category: 'Enrichment',
            thisMonth: 890,
            lastMonth: 1200,
            cost: 26.70,
            limit: 3000,
            successRate: 78,
            avgResponseTime: 1.8
        },
        {
            integration: 'Clearbit',
            icon: Building,
            category: 'Enrichment',
            thisMonth: 234,
            lastMonth: 456,
            cost: 18.72,
            limit: 2000,
            successRate: 92,
            avgResponseTime: 0.9
        },
        {
            integration: 'SendGrid',
            icon: Mail,
            category: 'Email',
            thisMonth: 3450,
            lastMonth: 2890,
            cost: 2.07,
            limit: 50000,
            successRate: 99,
            avgResponseTime: 0.3
        }
    ];

    const userUsage: UserUsage[] = [
        {
            user: 'Sarah Chen',
            email: 'sarah@company.com',
            credits: 12450,
            cost: 89.34,
            lastActivity: '2 hours ago',
            topIntegration: 'Hunter.io'
        },
        {
            user: 'Marcus Rodriguez',
            email: 'marcus@company.com',
            credits: 8920,
            cost: 67.12,
            lastActivity: '1 day ago',
            topIntegration: 'OpenAI GPT-4'
        },
        {
            user: 'Emily Watson',
            email: 'emily@company.com',
            credits: 6780,
            cost: 45.67,
            lastActivity: '3 hours ago',
            topIntegration: 'Apollo.io'
        },
        {
            user: 'Alex Johnson',
            email: 'alex@company.com',
            credits: 4560,
            cost: 34.22,
            lastActivity: '5 hours ago',
            topIntegration: 'Clearbit'
        }
    ];

    const dailyUsage: DailyUsage[] = [
        { date: '2024-01-01', credits: 1200, cost: 24.50, apiCalls: 890 },
        { date: '2024-01-02', credits: 1450, cost: 29.80, apiCalls: 1100 },
        { date: '2024-01-03', credits: 980, cost: 19.60, apiCalls: 720 },
        { date: '2024-01-04', credits: 1800, cost: 36.90, apiCalls: 1350 },
        { date: '2024-01-05', credits: 2100, cost: 42.30, apiCalls: 1580 },
        { date: '2024-01-06', credits: 1650, cost: 33.40, apiCalls: 1240 },
        { date: '2024-01-07', credits: 1920, cost: 38.50, apiCalls: 1450 },
    ];

    const totalCredits = usageData.reduce((sum, item) => sum + item.thisMonth, 0);
    const totalCost = usageData.reduce((sum, item) => sum + item.cost, 0);
    const totalLimit = usageData.reduce((sum, item) => sum + item.limit, 0);
    const avgSuccessRate = Math.round(usageData.reduce((sum, item) => sum + item.successRate, 0) / usageData.length);

    const monthlyBudget = 500;
    const budgetUsed = (totalCost / monthlyBudget) * 100;

    const getChangeIcon = (current: number, previous: number) => {
        const change = ((current - previous) / previous) * 100;
        if (change > 0) {
            return <TrendingUp className="w-4 h-4 text-success" />;
        } else if (change < 0) {
            return <TrendingDown className="w-4 h-4 text-destructive" />;
        }
        return <Activity className="w-4 h-4 text-muted-foreground" />;
    };

    const getChangePercent = (current: number, previous: number) => {
        const change = ((current - previous) / previous) * 100;
        return Math.abs(Math.round(change));
    };

    return (
        <div className="space-y-6">
            {/* Header Controls */}
            <div className="flex items-center justify-between">
                <div>
                    <h3 className="text-lg font-semibold">Usage Dashboard</h3>
                    <p className="text-sm text-muted-foreground">
                        Monitor your API usage, costs, and performance across all integrations
                    </p>
                </div>
                <div className="flex items-center gap-3">
                    <Select value={timeRange} onValueChange={setTimeRange}>
                        <SelectTrigger className="w-32">
                            <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem value="7d">Last 7 days</SelectItem>
                            <SelectItem value="30d">Last 30 days</SelectItem>
                            <SelectItem value="90d">Last 90 days</SelectItem>
                            <SelectItem value="1y">Last year</SelectItem>
                        </SelectContent>
                    </Select>
                    <Button variant="outline" size="sm" className="gap-2">
                        <Download className="w-4 h-4" />
                        Export
                    </Button>
                </div>
            </div>

            {/* Key Metrics */}
            <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-4">
                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center justify-between">
                            <div>
                                <p className="text-sm font-medium text-muted-foreground">Total Credits</p>
                                <p className="text-2xl font-bold">{totalCredits.toLocaleString()}</p>
                            </div>
                            <div className="flex items-center gap-1">
                                {getChangeIcon(totalCredits, 48920)}
                                <span className="text-sm text-muted-foreground">
                                    {getChangePercent(totalCredits, 48920)}%
                                </span>
                            </div>
                        </div>
                        <div className="mt-2">
                            <Progress value={(totalCredits / totalLimit) * 100} className="h-2" />
                            <p className="text-xs text-muted-foreground mt-1">
                                {Math.round((totalCredits / totalLimit) * 100)}% of limit used
                            </p>
                        </div>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center justify-between">
                            <div>
                                <p className="text-sm font-medium text-muted-foreground">Monthly Cost</p>
                                <p className="text-2xl font-bold">${totalCost.toFixed(2)}</p>
                            </div>
                            <div className="flex items-center gap-1">
                                {getChangeIcon(totalCost, 198.45)}
                                <span className="text-sm text-muted-foreground">
                                    {getChangePercent(totalCost, 198.45)}%
                                </span>
                            </div>
                        </div>
                        <div className="mt-2">
                            <Progress value={budgetUsed} className="h-2" />
                            <p className="text-xs text-muted-foreground mt-1">
                                {budgetUsed.toFixed(1)}% of ${monthlyBudget} budget
                            </p>
                        </div>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center justify-between">
                            <div>
                                <p className="text-sm font-medium text-muted-foreground">Success Rate</p>
                                <p className="text-2xl font-bold">{avgSuccessRate}%</p>
                            </div>
                            <CheckCircle className="w-8 h-8 text-success" />
                        </div>
                        <p className="text-xs text-muted-foreground mt-2">
                            Average across all integrations
                        </p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center justify-between">
                            <div>
                                <p className="text-sm font-medium text-muted-foreground">Active Users</p>
                                <p className="text-2xl font-bold">{userUsage.length}</p>
                            </div>
                            <Users className="w-8 h-8 text-primary" />
                        </div>
                        <p className="text-xs text-muted-foreground mt-2">
                            Team members using integrations
                        </p>
                    </CardContent>
                </Card>
            </div>

            {/* Budget Alert */}
            {budgetUsed > 80 && (
                <Card className="border-warning/25 bg-warning/10">
                    <CardContent className="p-4">
                        <div className="flex items-center gap-3">
                            <AlertTriangle className="w-5 h-5 text-warning" />
                            <div>
                                <p className="font-medium text-warning">Budget Alert</p>
                                <p className="text-sm text-warning">
                                    You've used {budgetUsed.toFixed(1)}% of your monthly budget. Consider optimizing usage or increasing your limit.
                                </p>
                            </div>
                            <Button variant="outline" size="sm" className="ml-auto">
                                <Settings className="w-4 h-4 mr-2" />
                                Manage Budget
                            </Button>
                        </div>
                    </CardContent>
                </Card>
            )}

            {/* Detailed Analytics */}
            <Tabs defaultValue="integrations" className="space-y-4">
                <TabsList className="grid w-full grid-cols-4">
                    <TabsTrigger value="integrations">By Integration</TabsTrigger>
                    <TabsTrigger value="users">By User</TabsTrigger>
                    <TabsTrigger value="trends">Trends</TabsTrigger>
                    <TabsTrigger value="alerts">Alerts</TabsTrigger>
                </TabsList>

                <TabsContent value="integrations" className="space-y-4">
                    <Card>
                        <CardHeader>
                            <CardTitle className="flex items-center justify-between">
                                <div className="flex items-center gap-2">
                                    <BarChart3 className="w-5 h-5" />
                                    Integration Usage Breakdown
                                </div>
                                <CopyButton text="// Integration usage analytics\n// API calls, costs, and performance metrics" />
                            </CardTitle>
                            <CardDescription>
                                Detailed usage statistics for each integration
                            </CardDescription>
                        </CardHeader>
                        <CardContent>
                            <div className="space-y-4">
                                {usageData.map((item) => (
                                    <div key={item.integration} className="border rounded-lg p-4">
                                        <div className="flex items-center justify-between mb-3">
                                            <div className="flex items-center gap-3">
                                                <div className="w-10 h-10 rounded-lg bg-muted flex items-center justify-center">
                                                    <item.icon className="w-5 h-5" />
                                                </div>
                                                <div>
                                                    <h4 className="font-medium">{item.integration}</h4>
                                                    <Badge variant="outline" className="text-xs">
                                                        {item.category}
                                                    </Badge>
                                                </div>
                                            </div>
                                            <div className="text-right">
                                                <p className="font-medium">${item.cost.toFixed(2)}</p>
                                                <p className="text-xs text-muted-foreground">
                                                    {item.thisMonth.toLocaleString()} calls
                                                </p>
                                            </div>
                                        </div>

                                        <div className="grid grid-cols-2 md:grid-cols-4 gap-4 text-sm">
                                            <div>
                                                <p className="text-muted-foreground">This Month</p>
                                                <div className="flex items-center gap-1">
                                                    <span className="font-medium">{item.thisMonth.toLocaleString()}</span>
                                                    {getChangeIcon(item.thisMonth, item.lastMonth)}
                                                    <span className="text-xs">
                                                        {getChangePercent(item.thisMonth, item.lastMonth)}%
                                                    </span>
                                                </div>
                                            </div>
                                            <div>
                                                <p className="text-muted-foreground">Success Rate</p>
                                                <p className="font-medium">{item.successRate}%</p>
                                            </div>
                                            <div>
                                                <p className="text-muted-foreground">Avg Response</p>
                                                <p className="font-medium">{item.avgResponseTime}s</p>
                                            </div>
                                            <div>
                                                <p className="text-muted-foreground">Usage</p>
                                                <Progress value={(item.thisMonth / item.limit) * 100} className="h-2 mt-1" />
                                                <p className="text-xs text-muted-foreground">
                                                    {Math.round((item.thisMonth / item.limit) * 100)}% of limit
                                                </p>
                                            </div>
                                        </div>
                                    </div>
                                ))}
                            </div>
                        </CardContent>
                    </Card>
                </TabsContent>

                <TabsContent value="users" className="space-y-4">
                    <Card>
                        <CardHeader>
                            <CardTitle className="flex items-center gap-2">
                                <Users className="w-5 h-5" />
                                User Usage Analytics
                            </CardTitle>
                            <CardDescription>
                                Track individual team member usage and costs
                            </CardDescription>
                        </CardHeader>
                        <CardContent>
                            <div className="space-y-4">
                                {userUsage.map((user) => (
                                    <div key={user.email} className="flex items-center justify-between p-4 border rounded-lg">
                                        <div className="flex items-center gap-3">
                                            <div className="w-10 h-10 rounded-full bg-primary/10 flex items-center justify-center">
                                                <span className="text-sm font-medium">
                                                    {user.user.split(' ').map(n => n[0]).join('')}
                                                </span>
                                            </div>
                                            <div>
                                                <h4 className="font-medium">{user.user}</h4>
                                                <p className="text-sm text-muted-foreground">{user.email}</p>
                                                <p className="text-xs text-muted-foreground">
                                                    Last active: {user.lastActivity}
                                                </p>
                                            </div>
                                        </div>
                                        <div className="text-right">
                                            <p className="font-medium">${user.cost.toFixed(2)}</p>
                                            <p className="text-sm text-muted-foreground">
                                                {user.credits.toLocaleString()} credits
                                            </p>
                                            <Badge variant="outline" className="text-xs mt-1">
                                                {user.topIntegration}
                                            </Badge>
                                        </div>
                                    </div>
                                ))}
                            </div>
                        </CardContent>
                    </Card>
                </TabsContent>

                <TabsContent value="trends" className="space-y-4">
                    <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
                        <Card>
                            <CardHeader>
                                <CardTitle className="flex items-center gap-2">
                                    <LineChart className="w-5 h-5" />
                                    Daily Usage Trend
                                </CardTitle>
                            </CardHeader>
                            <CardContent>
                                <div className="space-y-4">
                                    <div className="flex items-center justify-between">
                                        <span className="text-sm font-medium">Credits per Day</span>
                                        <Select value={selectedMetric} onValueChange={setSelectedMetric}>
                                            <SelectTrigger className="w-24">
                                                <SelectValue />
                                            </SelectTrigger>
                                            <SelectContent>
                                                <SelectItem value="credits">Credits</SelectItem>
                                                <SelectItem value="cost">Cost</SelectItem>
                                                <SelectItem value="calls">API Calls</SelectItem>
                                            </SelectContent>
                                        </Select>
                                    </div>

                                    {/* Simple chart representation */}
                                    <div className="space-y-2">
                                        {dailyUsage.map((day, index) => {
                                            const value = selectedMetric === 'credits' ? day.credits :
                                                selectedMetric === 'cost' ? day.cost : day.apiCalls;
                                            const maxValue = Math.max(...dailyUsage.map(d =>
                                                selectedMetric === 'credits' ? d.credits :
                                                    selectedMetric === 'cost' ? d.cost : d.apiCalls
                                            ));
                                            const percentage = (value / maxValue) * 100;

                                            return (
                                                <div key={day.date} className="flex items-center gap-3">
                                                    <span className="text-xs text-muted-foreground w-16">
                                                        {new Date(day.date).toLocaleDateString('en-US', { month: 'short', day: 'numeric' })}
                                                    </span>
                                                    <div className="flex-1 bg-muted rounded-full h-2">
                                                        <div
                                                            className="bg-primary h-2 rounded-full transition-all"
                                                            style={{ width: `${percentage}%` }}
                                                        />
                                                    </div>
                                                    <span className="text-xs font-medium w-12 text-right">
                                                        {selectedMetric === 'cost' ? `$${value.toFixed(2)}` : value.toLocaleString()}
                                                    </span>
                                                </div>
                                            );
                                        })}
                                    </div>
                                </div>
                            </CardContent>
                        </Card>

                        <Card>
                            <CardHeader>
                                <CardTitle className="flex items-center gap-2">
                                    <PieChart className="w-5 h-5" />
                                    Cost Distribution
                                </CardTitle>
                            </CardHeader>
                            <CardContent>
                                <div className="space-y-4">
                                    {usageData
                                        .sort((a, b) => b.cost - a.cost)
                                        .map((item, index) => {
                                            const percentage = (item.cost / totalCost) * 100;
                                            const colors = ['bg-primary', 'bg-success', 'bg-warning', 'bg-destructive', 'bg-primary'];

                                            return (
                                                <div key={item.integration} className="flex items-center gap-3">
                                                    <div className={`w-3 h-3 rounded-full ${colors[index % colors.length]}`} />
                                                    <div className="flex-1">
                                                        <div className="flex items-center justify-between">
                                                            <span className="text-sm font-medium">{item.integration}</span>
                                                            <span className="text-sm">${item.cost.toFixed(2)}</span>
                                                        </div>
                                                        <div className="flex items-center justify-between text-xs text-muted-foreground">
                                                            <span>{percentage.toFixed(1)}% of total</span>
                                                            <span>{item.thisMonth.toLocaleString()} calls</span>
                                                        </div>
                                                    </div>
                                                </div>
                                            );
                                        })}
                                </div>
                            </CardContent>
                        </Card>
                    </div>
                </TabsContent>

                <TabsContent value="alerts" className="space-y-4">
                    <Card>
                        <CardHeader>
                            <CardTitle className="flex items-center gap-2">
                                <AlertTriangle className="w-5 h-5" />
                                Usage Alerts & Recommendations
                            </CardTitle>
                            <CardDescription>
                                Automated insights and optimization suggestions
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="space-y-4">
                            <div className="border-l-4 border-warning bg-warning/10 p-4 rounded-r-lg">
                                <div className="flex items-center gap-2 mb-2">
                                    <AlertTriangle className="w-4 h-4 text-warning" />
                                    <span className="font-medium text-warning">High Usage Alert</span>
                                </div>
                                <p className="text-sm text-warning">
                                    OpenAI GPT-4 usage is 45% higher than last month. Consider optimizing prompts or switching to GPT-3.5 for non-critical tasks.
                                </p>
                                <Button variant="outline" size="sm" className="mt-2">
                                    View Optimization Tips
                                </Button>
                            </div>

                            <div className="border-l-4 border-success bg-success/10 p-4 rounded-r-lg">
                                <div className="flex items-center gap-2 mb-2">
                                    <CheckCircle className="w-4 h-4 text-success" />
                                    <span className="font-medium text-success">Efficiency Gained</span>
                                </div>
                                <p className="text-sm text-success">
                                    Hunter.io success rate improved by 12% this month due to waterfall optimization.
                                </p>
                            </div>

                            <div className="border-l-4 border-primary bg-primary/10 p-4 rounded-r-lg">
                                <div className="flex items-center gap-2 mb-2">
                                    <Sparkles className="w-4 h-4 text-primary" />
                                    <span className="font-medium text-primary">Recommendation</span>
                                </div>
                                <p className="text-sm text-primary">
                                    Based on usage patterns, upgrading to Apollo.io Pro plan could save you $23/month.
                                </p>
                                <Button variant="outline" size="sm" className="mt-2">
                                    Learn More
                                </Button>
                            </div>

                            <div className="border-l-4 border-destructive bg-destructive/10 p-4 rounded-r-lg">
                                <div className="flex items-center gap-2 mb-2">
                                    <XCircle className="w-4 h-4 text-destructive" />
                                    <span className="font-medium text-destructive">Integration Issue</span>
                                </div>
                                <p className="text-sm text-destructive">
                                    Clearbit API has been returning errors for 23% of requests in the last 24 hours.
                                </p>
                                <Button variant="outline" size="sm" className="mt-2">
                                    Check Status
                                </Button>
                            </div>
                        </CardContent>
                    </Card>
                </TabsContent>
            </Tabs>
        </div>
    );
}