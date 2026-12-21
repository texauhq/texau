import React, { useState } from 'react';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@repo/design-system/components/ui/card';
import { Button } from '@repo/design-system/components/ui/button';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Progress } from '@repo/design-system/components/ui/progress';
import { Separator } from '@repo/design-system/components/ui/separator';
import { CopyButton } from '@repo/design-system/components/ui/CopyButton';
import {
    ArrowDown,
    CheckCircle,
    XCircle,
    Clock,
    Mail,
    Search,
    Globe,
    Shield,
    Zap,
    AlertTriangle,
    TrendingUp,
    Database,
    Eye
} from 'lucide-react';

interface EnrichmentProvider {
    id: string;
    name: string;
    icon: React.ElementType;
    status: 'pending' | 'running' | 'success' | 'failed' | 'skipped';
    confidence?: number;
    result?: string;
    cost: number;
    processingTime?: number;
    successRate: number;
}

interface EnrichmentRecord {
    id: string;
    name: string;
    company: string;
    linkedinUrl: string;
    providers: EnrichmentProvider[];
    finalEmail?: string;
    totalCost: number;
}

export function EnrichmentWaterfall() {
    const [selectedRecord, setSelectedRecord] = useState<string>('1');

    const records: EnrichmentRecord[] = [
        {
            id: '1',
            name: 'Sarah Chen',
            company: 'Stripe',
            linkedinUrl: 'linkedin.com/in/sarahchen',
            totalCost: 0.15,
            finalEmail: 'sarah.chen@stripe.com',
            providers: [
                {
                    id: 'hunter',
                    name: 'Hunter.io',
                    icon: Search,
                    status: 'success',
                    confidence: 95,
                    result: 'sarah.chen@stripe.com',
                    cost: 0.05,
                    processingTime: 1.2,
                    successRate: 85
                },
                {
                    id: 'apollo',
                    name: 'Apollo',
                    icon: Globe,
                    status: 'skipped',
                    confidence: 0,
                    cost: 0.03,
                    successRate: 78
                },
                {
                    id: 'debounce',
                    name: 'Debounce',
                    icon: Shield,
                    status: 'skipped',
                    confidence: 0,
                    cost: 0.02,
                    successRate: 92
                }
            ]
        },
        {
            id: '2',
            name: 'Marcus Rodriguez',
            company: 'Notion',
            linkedinUrl: 'linkedin.com/in/marcusrodriguez',
            totalCost: 0.10,
            providers: [
                {
                    id: 'hunter',
                    name: 'Hunter.io',
                    icon: Search,
                    status: 'failed',
                    confidence: 0,
                    cost: 0.05,
                    processingTime: 1.8,
                    successRate: 85
                },
                {
                    id: 'apollo',
                    name: 'Apollo',
                    icon: Globe,
                    status: 'success',
                    confidence: 78,
                    result: 'marcus@notion.so',
                    cost: 0.03,
                    processingTime: 2.1,
                    successRate: 78
                },
                {
                    id: 'debounce',
                    name: 'Debounce',
                    icon: Shield,
                    status: 'skipped',
                    confidence: 0,
                    cost: 0.02,
                    successRate: 92
                }
            ],
            finalEmail: 'marcus@notion.so'
        },
        {
            id: '3',
            name: 'Emily Watson',
            company: 'Figma',
            linkedinUrl: 'linkedin.com/in/emilywatson',
            totalCost: 0.10,
            providers: [
                {
                    id: 'hunter',
                    name: 'Hunter.io',
                    icon: Search,
                    status: 'failed',
                    confidence: 0,
                    cost: 0.05,
                    processingTime: 1.5,
                    successRate: 85
                },
                {
                    id: 'apollo',
                    name: 'Apollo',
                    icon: Globe,
                    status: 'failed',
                    confidence: 0,
                    cost: 0.03,
                    processingTime: 2.3,
                    successRate: 78
                },
                {
                    id: 'debounce',
                    name: 'Debounce',
                    icon: Shield,
                    status: 'running',
                    confidence: 0,
                    cost: 0.02,
                    successRate: 92
                }
            ]
        }
    ];

    const currentRecord = records.find(r => r.id === selectedRecord)!;

    const getStatusIcon = (status: EnrichmentProvider['status']) => {
        switch (status) {
            case 'success':
                return <CheckCircle className="w-4 h-4 text-success" />;
            case 'failed':
                return <XCircle className="w-4 h-4 text-destructive" />;
            case 'running':
                return <Clock className="w-4 h-4 text-warning animate-spin" />;
            case 'skipped':
                return <Eye className="w-4 h-4 text-muted-foreground" />;
            default:
                return <Clock className="w-4 h-4 text-muted-foreground" />;
        }
    };

    const getStatusColor = (status: EnrichmentProvider['status']) => {
        switch (status) {
            case 'success':
                return 'border-success/25 bg-success/10';
            case 'failed':
                return 'border-destructive/25 bg-destructive/10';
            case 'running':
                return 'border-warning/25 bg-warning/10';
            case 'skipped':
                return 'border-muted bg-muted/30';
            default:
                return 'border-border bg-muted';
        }
    };

    const successfulRecords = records.filter(r => r.finalEmail).length;
    const totalRecords = records.length;
    const successRate = Math.round((successfulRecords / totalRecords) * 100);
    const totalCost = records.reduce((sum, r) => sum + r.totalCost, 0);

    return (
        <div className="space-y-6">
            {/* Stats Overview */}
            <div className="grid grid-cols-1 md:grid-cols-4 gap-4">
                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <Database className="w-4 h-4 text-muted-foreground" />
                            <span className="text-sm font-medium">Total Records</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{totalRecords}</p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <CheckCircle className="w-4 h-4 text-success" />
                            <span className="text-sm font-medium">Success Rate</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{successRate}%</p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <Mail className="w-4 h-4 text-primary" />
                            <span className="text-sm font-medium">Emails Found</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{successfulRecords}</p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <Zap className="w-4 h-4 text-warning" />
                            <span className="text-sm font-medium">Total Cost</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">${totalCost.toFixed(2)}</p>
                    </CardContent>
                </Card>
            </div>

            <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
                {/* Record List */}
                <Card>
                    <CardHeader>
                        <CardTitle className="flex items-center justify-between">
                            <span>Enrichment Records</span>
                            <CopyButton text="// Waterfall enrichment results\n// Hunter -> Apollo -> Debounce sequence" />
                        </CardTitle>
                        <CardDescription>Click on a record to see the waterfall process</CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-3">
                        {records.map((record) => (
                            <div
                                key={record.id}
                                className={`p-3 border rounded-lg cursor-pointer transition-colors ${selectedRecord === record.id ? 'border-primary bg-primary/5' : 'hover:bg-muted/50'
                                    }`}
                                onClick={() => setSelectedRecord(record.id)}
                            >
                                <div className="flex items-center justify-between">
                                    <div>
                                        <p className="font-medium">{record.name}</p>
                                        <p className="text-sm text-muted-foreground">{record.company}</p>
                                    </div>
                                    <div className="text-right">
                                        {record.finalEmail ? (
                                            <Badge className="bg-success/15 text-success hover:bg-success/25">
                                                Found
                                            </Badge>
                                        ) : (
                                            <Badge variant="outline">Processing</Badge>
                                        )}
                                        <p className="text-xs text-muted-foreground mt-1">
                                            ${record.totalCost.toFixed(3)}
                                        </p>
                                    </div>
                                </div>
                            </div>
                        ))}
                    </CardContent>
                </Card>

                {/* Waterfall Process */}
                <Card>
                    <CardHeader>
                        <CardTitle className="flex items-center gap-2">
                            <TrendingUp className="w-5 h-5" />
                            Waterfall Process: {currentRecord.name}
                        </CardTitle>
                        <CardDescription>
                            Sequential enrichment process with automatic fallback
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        {/* Final Result */}
                        {currentRecord.finalEmail && (
                            <div className="bg-success/10 border border-success/25 rounded-lg p-4">
                                <div className="flex items-center gap-2 mb-2">
                                    <CheckCircle className="w-4 h-4 text-success" />
                                    <span className="font-medium text-success">Email Found</span>
                                </div>
                                <p className="text-sm text-success">
                                    {currentRecord.finalEmail}
                                </p>
                            </div>
                        )}

                        {/* Provider Steps */}
                        <div className="space-y-3">
                            {currentRecord.providers.map((provider, index) => (
                                <div key={provider.id}>
                                    <div className={`border rounded-lg p-4 ${getStatusColor(provider.status)}`}>
                                        <div className="flex items-center justify-between mb-2">
                                            <div className="flex items-center gap-2">
                                                <provider.icon className="w-4 h-4" />
                                                <span className="font-medium">{provider.name}</span>
                                                {getStatusIcon(provider.status)}
                                            </div>
                                            <div className="text-right">
                                                <Badge variant="outline" className="text-xs">
                                                    ${provider.cost.toFixed(3)}
                                                </Badge>
                                                <p className="text-xs text-muted-foreground">
                                                    {provider.successRate}% success rate
                                                </p>
                                            </div>
                                        </div>

                                        {provider.status === 'success' && (
                                            <div className="space-y-2">
                                                <div className="flex items-center justify-between">
                                                    <span className="text-sm">Confidence</span>
                                                    <span className="text-sm font-medium">{provider.confidence}%</span>
                                                </div>
                                                <Progress value={provider.confidence} className="h-2" />
                                                <p className="text-sm text-muted-foreground">
                                                    Result: {provider.result}
                                                </p>
                                                <p className="text-xs text-muted-foreground">
                                                    Processing time: {provider.processingTime}s
                                                </p>
                                            </div>
                                        )}

                                        {provider.status === 'failed' && (
                                            <div className="space-y-1">
                                                <p className="text-sm text-destructive">No results found</p>
                                                <p className="text-xs text-muted-foreground">
                                                    Processing time: {provider.processingTime}s
                                                </p>
                                            </div>
                                        )}

                                        {provider.status === 'running' && (
                                            <div className="space-y-2">
                                                <p className="text-sm text-warning">Searching...</p>
                                                <Progress value={65} className="h-2" />
                                            </div>
                                        )}

                                        {provider.status === 'skipped' && (
                                            <p className="text-sm text-muted-foreground">
                                                Skipped - email found in previous step
                                            </p>
                                        )}
                                    </div>

                                    {index < currentRecord.providers.length - 1 && (
                                        <div className="flex justify-center py-1">
                                            <ArrowDown className={`w-4 h-4 ${provider.status === 'failed' ? 'text-destructive' : 'text-muted-foreground'
                                                }`} />
                                        </div>
                                    )}
                                </div>
                            ))}
                        </div>

                        {/* Waterfall Logic Explanation */}
                        <div className="bg-muted/50 rounded-lg p-4">
                            <h4 className="font-medium mb-2 flex items-center gap-2">
                                <AlertTriangle className="w-4 h-4" />
                                Waterfall Logic
                            </h4>
                            <ul className="text-sm text-muted-foreground space-y-1">
                                <li>• Start with highest success rate provider (Hunter.io)</li>
                                <li>• If confidence &lt; 80% or no result, try next provider</li>
                                <li>• Stop at first high-confidence result</li>
                                <li>• Minimize costs while maximizing success rate</li>
                            </ul>
                        </div>
                    </CardContent>
                </Card>
            </div>
        </div>
    );
}