import React, { useState } from 'react';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@repo/design-system/components/ui/card';
import { Button } from '@repo/design-system/components/ui/button';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { Switch } from '@repo/design-system/components/ui/switch';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@repo/design-system/components/ui/tabs';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from '@repo/design-system/components/ui/dialog';
import { Alert, AlertDescription } from '@repo/design-system/components/ui/alert';
import { Separator } from '@repo/design-system/components/ui/separator';
import { CopyButton } from '@repo/design-system/components/ui/CopyButton';
import {
    Shield,
    Key,
    Settings,
    CheckCircle,
    XCircle,
    AlertTriangle,
    Plus,
    Edit,
    Trash2,
    Eye,
    EyeOff,
    Globe,
    Database,
    Mail,
    Search,
    Bot,
    Webhook,
    Building,
    Users,
    BarChart3,
    CreditCard,
    Zap,
    Link,
    Activity,
    Lock,
    Unlock,
    RefreshCw
} from 'lucide-react';

interface Integration {
    id: string;
    name: string;
    category: 'enrichment' | 'ai' | 'crm' | 'email' | 'webhook' | 'analytics';
    icon: React.ElementType;
    status: 'connected' | 'disconnected' | 'error' | 'testing';
    description: string;
    pricing: string;
    features: string[];
    hasApiKey: boolean;
    lastUsed?: string;
    monthlyUsage?: number;
    monthlyLimit?: number;
    creditsPerUse?: number;
}

const integrations: Integration[] = [
    {
        id: 'hunter',
        name: 'Hunter.io',
        category: 'enrichment',
        icon: Search,
        status: 'connected',
        description: 'Find professional email addresses and verify them',
        pricing: '$0.05 per search',
        features: ['Email finder', 'Email verifier', 'Domain search', 'Bulk operations'],
        hasApiKey: true,
        lastUsed: '2 hours ago',
        monthlyUsage: 1240,
        monthlyLimit: 5000,
        creditsPerUse: 1
    },
    {
        id: 'apollo',
        name: 'Apollo.io',
        category: 'enrichment',
        icon: Globe,
        status: 'connected',
        description: 'B2B contact and company data enrichment',
        pricing: '$0.03 per enrichment',
        features: ['Contact data', 'Company data', 'Technographics', 'Intent data'],
        hasApiKey: true,
        lastUsed: '1 day ago',
        monthlyUsage: 890,
        monthlyLimit: 3000,
        creditsPerUse: 1
    },
    {
        id: 'clearbit',
        name: 'Clearbit',
        category: 'enrichment',
        icon: Building,
        status: 'error',
        description: 'Company and person data enrichment',
        pricing: '$0.08 per lookup',
        features: ['Person enrichment', 'Company enrichment', 'Prospector', 'Reveal'],
        hasApiKey: true,
        lastUsed: '3 days ago',
        monthlyUsage: 234,
        monthlyLimit: 2000,
        creditsPerUse: 2
    },
    {
        id: 'openai',
        name: 'OpenAI GPT-4',
        category: 'ai',
        icon: Bot,
        status: 'connected',
        description: 'AI-powered content generation and analysis',
        pricing: '$0.03 per 1K tokens',
        features: ['Text generation', 'Content analysis', 'Personalization', 'Translation'],
        hasApiKey: true,
        lastUsed: '30 minutes ago',
        monthlyUsage: 45000,
        monthlyLimit: 100000,
        creditsPerUse: 3
    },
    {
        id: 'hubspot',
        name: 'HubSpot',
        category: 'crm',
        icon: Database,
        status: 'connected',
        description: 'CRM integration for bi-directional sync',
        pricing: 'Free with HubSpot',
        features: ['Contact sync', 'Deal sync', 'Company sync', 'Custom properties'],
        hasApiKey: true,
        lastUsed: '1 hour ago',
        monthlyUsage: 2100,
        monthlyLimit: 10000,
        creditsPerUse: 0
    },
    {
        id: 'salesforce',
        name: 'Salesforce',
        category: 'crm',
        icon: Building,
        status: 'disconnected',
        description: 'Salesforce CRM integration',
        pricing: 'Free with Salesforce',
        features: ['Lead sync', 'Account sync', 'Opportunity sync', 'Custom fields'],
        hasApiKey: false,
        creditsPerUse: 0
    },
    {
        id: 'sendgrid',
        name: 'SendGrid',
        category: 'email',
        icon: Mail,
        status: 'testing',
        description: 'Email delivery and analytics',
        pricing: '$0.0006 per email',
        features: ['Email delivery', 'Analytics', 'Templates', 'A/B testing'],
        hasApiKey: true,
        lastUsed: 'Testing...',
        monthlyUsage: 0,
        monthlyLimit: 50000,
        creditsPerUse: 1
    },
    {
        id: 'zapier',
        name: 'Zapier',
        category: 'webhook',
        icon: Webhook,
        status: 'connected',
        description: 'Automation and workflow triggers',
        pricing: 'Based on Zapier plan',
        features: ['Workflow triggers', 'Data sync', 'Automation', 'Multi-step zaps'],
        hasApiKey: true,
        lastUsed: '4 hours ago',
        monthlyUsage: 156,
        monthlyLimit: 1000,
        creditsPerUse: 0
    }
];

export function IntegrationsManager() {
    const [selectedIntegration, setSelectedIntegration] = useState<Integration | null>(null);
    const [showApiKey, setShowApiKey] = useState<{ [key: string]: boolean }>({});
    const [isAddingIntegration, setIsAddingIntegration] = useState(false);

    const getStatusIcon = (status: Integration['status']) => {
        switch (status) {
            case 'connected':
                return <CheckCircle className="w-4 h-4 text-success" />;
            case 'error':
                return <XCircle className="w-4 h-4 text-destructive" />;
            case 'testing':
                return <RefreshCw className="w-4 h-4 text-warning animate-spin" />;
            default:
                return <XCircle className="w-4 h-4 text-muted-foreground" />;
        }
    };

    const getStatusColor = (status: Integration['status']) => {
        switch (status) {
            case 'connected':
                return 'border-success/25 bg-success/10';
            case 'error':
                return 'border-destructive/25 bg-destructive/10';
            case 'testing':
                return 'border-warning/25 bg-warning/10';
            default:
                return 'border-border bg-muted';
        }
    };

    const getCategoryIcon = (category: Integration['category']) => {
        switch (category) {
            case 'enrichment':
                return Search;
            case 'ai':
                return Bot;
            case 'crm':
                return Database;
            case 'email':
                return Mail;
            case 'webhook':
                return Webhook;
            case 'analytics':
                return BarChart3;
            default:
                return Globe;
        }
    };

    const connectedIntegrations = integrations.filter(i => i.status === 'connected').length;
    const totalCreditsUsed = integrations.reduce((sum, i) => sum + (i.monthlyUsage || 0) * (i.creditsPerUse || 0), 0);
    const errorIntegrations = integrations.filter(i => i.status === 'error').length;

    return (
        <div className="space-y-6">
            {/* Stats Overview */}
            <div className="grid grid-cols-1 md:grid-cols-4 gap-4">
                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <Link className="w-4 h-4 text-primary" />
                            <span className="text-sm font-medium">Connected</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{connectedIntegrations}</p>
                        <p className="text-xs text-muted-foreground">of {integrations.length} integrations</p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <Zap className="w-4 h-4 text-warning" />
                            <span className="text-sm font-medium">Credits Used</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{totalCreditsUsed.toLocaleString()}</p>
                        <p className="text-xs text-muted-foreground">this month</p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <Activity className="w-4 h-4 text-success" />
                            <span className="text-sm font-medium">Active APIs</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{integrations.filter(i => i.lastUsed && i.status === 'connected').length}</p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <AlertTriangle className="w-4 h-4 text-destructive" />
                            <span className="text-sm font-medium">Issues</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{errorIntegrations}</p>
                        <p className="text-xs text-muted-foreground">need attention</p>
                    </CardContent>
                </Card>
            </div>

            {/* Main Content */}
            <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
                {/* Integrations List */}
                <div className="lg:col-span-2">
                    <Card>
                        <CardHeader>
                            <CardTitle className="flex items-center justify-between">
                                <div className="flex items-center gap-2">
                                    <Shield className="w-5 h-5" />
                                    API Integrations
                                </div>
                                <div className="flex items-center gap-2">
                                    <CopyButton text="// API integrations management\n// Secure key storage and usage tracking" />
                                    <Button size="sm" onClick={() => setIsAddingIntegration(true)} className="gap-2">
                                        <Plus className="w-4 h-4" />
                                        Add Integration
                                    </Button>
                                </div>
                            </CardTitle>
                            <CardDescription>
                                Manage your third-party API keys and monitor usage across all integrations
                            </CardDescription>
                        </CardHeader>
                        <CardContent>
                            <Tabs defaultValue="all">
                                <TabsList className="grid w-full grid-cols-6">
                                    <TabsTrigger value="all">All</TabsTrigger>
                                    <TabsTrigger value="enrichment">Enrichment</TabsTrigger>
                                    <TabsTrigger value="ai">AI</TabsTrigger>
                                    <TabsTrigger value="crm">CRM</TabsTrigger>
                                    <TabsTrigger value="email">Email</TabsTrigger>
                                    <TabsTrigger value="webhook">Webhooks</TabsTrigger>
                                </TabsList>

                                <TabsContent value="all" className="space-y-4 mt-4">
                                    {integrations.map((integration) => {
                                        const CategoryIcon = getCategoryIcon(integration.category);
                                        return (
                                            <div
                                                key={integration.id}
                                                className={`border rounded-lg p-4 cursor-pointer transition-colors hover:bg-muted/30 ${getStatusColor(integration.status)}`}
                                                onClick={() => setSelectedIntegration(integration)}
                                            >
                                                <div className="flex items-center justify-between">
                                                    <div className="flex items-center gap-3">
                                                        <div className="w-10 h-10 rounded-lg bg-background border flex items-center justify-center">
                                                            <integration.icon className="w-5 h-5" />
                                                        </div>
                                                        <div>
                                                            <div className="flex items-center gap-2">
                                                                <h4 className="font-medium">{integration.name}</h4>
                                                                {getStatusIcon(integration.status)}
                                                                <Badge variant="outline" className="text-xs">
                                                                    <CategoryIcon className="w-3 h-3 mr-1" />
                                                                    {integration.category}
                                                                </Badge>
                                                            </div>
                                                            <p className="text-sm text-muted-foreground">
                                                                {integration.description}
                                                            </p>
                                                            {integration.lastUsed && (
                                                                <p className="text-xs text-muted-foreground">
                                                                    Last used: {integration.lastUsed}
                                                                </p>
                                                            )}
                                                        </div>
                                                    </div>

                                                    <div className="text-right">
                                                        <p className="text-sm font-medium">{integration.pricing}</p>
                                                        {integration.monthlyUsage !== undefined && (
                                                            <p className="text-xs text-muted-foreground">
                                                                {integration.monthlyUsage.toLocaleString()} / {integration.monthlyLimit?.toLocaleString()} uses
                                                            </p>
                                                        )}
                                                    </div>
                                                </div>
                                            </div>
                                        );
                                    })}
                                </TabsContent>

                                {/* Category-specific tabs would filter the integrations */}
                                {['enrichment', 'ai', 'crm', 'email', 'webhook'].map(category => (
                                    <TabsContent key={category} value={category} className="space-y-4 mt-4">
                                        {integrations
                                            .filter(i => i.category === category)
                                            .map((integration) => {
                                                const CategoryIcon = getCategoryIcon(integration.category);
                                                return (
                                                    <div
                                                        key={integration.id}
                                                        className={`border rounded-lg p-4 cursor-pointer transition-colors hover:bg-muted/30 ${getStatusColor(integration.status)}`}
                                                        onClick={() => setSelectedIntegration(integration)}
                                                    >
                                                        <div className="flex items-center justify-between">
                                                            <div className="flex items-center gap-3">
                                                                <div className="w-10 h-10 rounded-lg bg-background border flex items-center justify-center">
                                                                    <integration.icon className="w-5 h-5" />
                                                                </div>
                                                                <div>
                                                                    <div className="flex items-center gap-2">
                                                                        <h4 className="font-medium">{integration.name}</h4>
                                                                        {getStatusIcon(integration.status)}
                                                                    </div>
                                                                    <p className="text-sm text-muted-foreground">
                                                                        {integration.description}
                                                                    </p>
                                                                </div>
                                                            </div>
                                                            <div className="text-right">
                                                                <p className="text-sm font-medium">{integration.pricing}</p>
                                                                {integration.monthlyUsage !== undefined && (
                                                                    <p className="text-xs text-muted-foreground">
                                                                        {integration.monthlyUsage.toLocaleString()} uses
                                                                    </p>
                                                                )}
                                                            </div>
                                                        </div>
                                                    </div>
                                                );
                                            })}
                                    </TabsContent>
                                ))}
                            </Tabs>
                        </CardContent>
                    </Card>
                </div>

                {/* Integration Details */}
                <div>
                    <Card>
                        <CardHeader>
                            <CardTitle className="flex items-center gap-2">
                                <Key className="w-5 h-5" />
                                {selectedIntegration ? selectedIntegration.name : 'Select Integration'}
                            </CardTitle>
                            <CardDescription>
                                {selectedIntegration ? 'Configure and manage this integration' : 'Click on an integration to view details'}
                            </CardDescription>
                        </CardHeader>
                        <CardContent>
                            {selectedIntegration ? (
                                <div className="space-y-4">
                                    {/* Status */}
                                    <div className="flex items-center justify-between">
                                        <span className="text-sm font-medium">Status</span>
                                        <div className="flex items-center gap-2">
                                            {getStatusIcon(selectedIntegration.status)}
                                            <span className="text-sm capitalize">{selectedIntegration.status}</span>
                                        </div>
                                    </div>

                                    {selectedIntegration.status === 'error' && (
                                        <Alert>
                                            <AlertTriangle className="h-4 w-4" />
                                            <AlertDescription>
                                                API key is invalid or has expired. Please update your credentials.
                                            </AlertDescription>
                                        </Alert>
                                    )}

                                    <Separator />

                                    {/* API Key Management */}
                                    <div className="space-y-3">
                                        <div className="flex items-center justify-between">
                                            <Label>API Key</Label>
                                            <div className="flex items-center gap-2">
                                                <Switch
                                                    checked={selectedIntegration.hasApiKey}
                                                    disabled
                                                />
                                                <span className="text-xs text-muted-foreground">
                                                    {selectedIntegration.hasApiKey ? 'Configured' : 'Not set'}
                                                </span>
                                            </div>
                                        </div>

                                        {selectedIntegration.hasApiKey && (
                                            <div className="flex gap-2">
                                                <Input
                                                    type={showApiKey[selectedIntegration.id] ? 'text' : 'password'}
                                                    value="sk-1234...5678"
                                                    readOnly
                                                    className="font-mono text-xs"
                                                />
                                                <Button
                                                    variant="outline"
                                                    size="sm"
                                                    onClick={() => setShowApiKey({
                                                        ...showApiKey,
                                                        [selectedIntegration.id]: !showApiKey[selectedIntegration.id]
                                                    })}
                                                >
                                                    {showApiKey[selectedIntegration.id] ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
                                                </Button>
                                                <Button variant="outline" size="sm">
                                                    <Edit className="w-4 h-4" />
                                                </Button>
                                            </div>
                                        )}
                                    </div>

                                    <Separator />

                                    {/* Usage Stats */}
                                    {selectedIntegration.monthlyUsage !== undefined && (
                                        <div className="space-y-3">
                                            <h4 className="font-medium">Usage This Month</h4>
                                            <div className="space-y-2">
                                                <div className="flex justify-between text-sm">
                                                    <span>API Calls</span>
                                                    <span>{selectedIntegration.monthlyUsage.toLocaleString()} / {selectedIntegration.monthlyLimit?.toLocaleString()}</span>
                                                </div>
                                                <div className="w-full bg-muted rounded-full h-2">
                                                    <div
                                                        className="bg-primary h-2 rounded-full transition-all"
                                                        style={{
                                                            width: `${Math.min((selectedIntegration.monthlyUsage / (selectedIntegration.monthlyLimit || 1)) * 100, 100)}%`
                                                        }}
                                                    />
                                                </div>
                                                <div className="flex justify-between text-xs text-muted-foreground">
                                                    <span>Credits: {(selectedIntegration.monthlyUsage * (selectedIntegration.creditsPerUse || 0)).toLocaleString()}</span>
                                                    <span>{Math.round((selectedIntegration.monthlyUsage / (selectedIntegration.monthlyLimit || 1)) * 100)}% used</span>
                                                </div>
                                            </div>
                                        </div>
                                    )}

                                    <Separator />

                                    {/* Features */}
                                    <div className="space-y-3">
                                        <h4 className="font-medium">Features</h4>
                                        <div className="space-y-1">
                                            {selectedIntegration.features.map((feature) => (
                                                <div key={feature} className="flex items-center gap-2 text-sm">
                                                    <CheckCircle className="w-3 h-3 text-success" />
                                                    {feature}
                                                </div>
                                            ))}
                                        </div>
                                    </div>

                                    <Separator />

                                    {/* Actions */}
                                    <div className="space-y-2">
                                        <Button variant="outline" className="w-full gap-2">
                                            <RefreshCw className="w-4 h-4" />
                                            Test Connection
                                        </Button>
                                        {selectedIntegration.status === 'connected' ? (
                                            <Button variant="outline" className="w-full gap-2">
                                                <Lock className="w-4 h-4" />
                                                Disconnect
                                            </Button>
                                        ) : (
                                            <Button className="w-full gap-2">
                                                <Unlock className="w-4 h-4" />
                                                Connect
                                            </Button>
                                        )}
                                    </div>
                                </div>
                            ) : (
                                <div className="text-center py-8 text-muted-foreground">
                                    <Settings className="w-12 h-12 mx-auto mb-4 opacity-50" />
                                    <p>Select an integration to view details</p>
                                    <p className="text-sm">Configure API keys and monitor usage</p>
                                </div>
                            )}
                        </CardContent>
                    </Card>
                </div>
            </div>
        </div>
    );
}