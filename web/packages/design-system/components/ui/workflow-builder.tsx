import React, { useState } from 'react';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@repo/design-system/components/ui/card';
import { Button } from '@repo/design-system/components/ui/button';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@repo/design-system/components/ui/select';
import { Textarea } from '@repo/design-system/components/ui/textarea';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from '@repo/design-system/components/ui/dialog';
import { Separator } from '@repo/design-system/components/ui/separator';
import { CopyButton } from '@repo/design-system/components/ui/CopyButton';
import {
    Plus,
    Database,
    Mail,
    Search,
    Bot,
    Globe,
    Building,
    Users,
    ArrowDown,
    ArrowRight,
    Settings,
    Play,
    Pause,
    MoreHorizontal,
    Zap,
    Target,
    Filter,
    Upload,
    Download,
    Link,
    Webhook,
    Eye,
    CheckCircle,
    AlertCircle,
    Clock,
    Trash2
} from 'lucide-react';

interface WorkflowStep {
    id: string;
    type: 'import' | 'enrich' | 'ai' | 'filter' | 'export' | 'webhook';
    name: string;
    icon: React.ElementType;
    status: 'pending' | 'running' | 'completed' | 'failed';
    config: Record<string, any>;
    credits?: number;
}

const stepTypes = [
    { type: 'import', name: 'Import Data', icon: Upload, color: 'bg-primary' },
    { type: 'enrich', name: 'Enrich Data', icon: Database, color: 'bg-success' },
    { type: 'ai', name: 'AI Generation', icon: Bot, color: 'bg-primary' },
    { type: 'filter', name: 'Filter & Clean', icon: Filter, color: 'bg-warning' },
    { type: 'export', name: 'Export Data', icon: Download, color: 'bg-teal-500' },
    { type: 'webhook', name: 'Webhook', icon: Webhook, color: 'bg-pink-500' },
];

export function WorkflowBuilder() {
    const [workflow, setWorkflow] = useState<WorkflowStep[]>([
        {
            id: '1',
            type: 'import',
            name: 'Import LinkedIn URLs',
            icon: Upload,
            status: 'completed',
            config: { source: 'csv', file: 'linkedin_profiles.csv', rows: 500 }
        },
        {
            id: '2',
            type: 'enrich',
            name: 'Find Email Addresses',
            icon: Mail,
            status: 'running',
            config: {
                sources: ['Hunter', 'Apollo', 'Debounce'],
                waterfall: true,
                fallback: true
            },
            credits: 250
        },
        {
            id: '3',
            type: 'enrich',
            name: 'Company Tech Stack',
            icon: Building,
            status: 'pending',
            config: {
                provider: 'BuiltWith',
                fields: ['CRM', 'Marketing Automation', 'Analytics']
            },
            credits: 150
        },
        {
            id: '4',
            type: 'ai',
            name: 'Generate Opening Lines',
            icon: Bot,
            status: 'pending',
            config: {
                model: 'GPT-4',
                prompt: 'Write a personalized opening line based on {linkedin_post_text}',
                temperature: 0.7
            },
            credits: 100
        }
    ]);

    const [selectedStep, setSelectedStep] = useState<WorkflowStep | null>(null);
    const [isRunning, setIsRunning] = useState(false);

    const addStep = (type: string) => {
        const stepType = stepTypes.find(st => st.type === type);
        if (stepType) {
            const newStep: WorkflowStep = {
                id: Date.now().toString(),
                type: type as WorkflowStep['type'],
                name: stepType.name,
                icon: stepType.icon,
                status: 'pending',
                config: {}
            };
            setWorkflow([...workflow, newStep]);
        }
    };

    const removeStep = (id: string) => {
        setWorkflow(workflow.filter(step => step.id !== id));
    };

    const getStatusIcon = (status: WorkflowStep['status']) => {
        switch (status) {
            case 'completed':
                return <CheckCircle className="w-4 h-4 text-success" />;
            case 'running':
                return <Clock className="w-4 h-4 text-warning animate-spin" />;
            case 'failed':
                return <AlertCircle className="w-4 h-4 text-destructive" />;
            default:
                return <Clock className="w-4 h-4 text-muted-foreground" />;
        }
    };

    const totalCredits = workflow.reduce((sum, step) => sum + (step.credits || 0), 0);

    return (
        <div className="space-y-6">
            {/* Workflow Header */}
            <div className="flex items-center justify-between">
                <div>
                    <h3 className="text-lg font-semibold">Lead Enrichment Workflow</h3>
                    <p className="text-sm text-muted-foreground">
                        Automated LinkedIn to Email pipeline with AI personalization
                    </p>
                </div>
                <div className="flex items-center gap-3">
                    <Badge variant="outline" className="gap-1">
                        <Zap className="w-3 h-3" />
                        {totalCredits} credits
                    </Badge>
                    <Button
                        size="sm"
                        variant={isRunning ? "outline" : "default"}
                        onClick={() => setIsRunning(!isRunning)}
                        className="gap-2"
                    >
                        {isRunning ? <Pause className="w-4 h-4" /> : <Play className="w-4 h-4" />}
                        {isRunning ? 'Pause' : 'Run Workflow'}
                    </Button>
                </div>
            </div>

            {/* Workflow Canvas */}
            <Card>
                <CardContent className="p-6">
                    <div className="space-y-4">
                        {workflow.map((step, index) => (
                            <div key={step.id} className="relative">
                                {/* Step Card */}
                                <div
                                    className="border rounded-lg p-4 hover:shadow-sm transition-shadow cursor-pointer"
                                    onClick={() => setSelectedStep(step)}
                                >
                                    <div className="flex items-center justify-between">
                                        <div className="flex items-center gap-3">
                                            <div className={`w-8 h-8 rounded-lg ${stepTypes.find(st => st.type === step.type)?.color} flex items-center justify-center`}>
                                                <step.icon className="w-4 h-4 text-white" />
                                            </div>
                                            <div>
                                                <h4 className="font-medium">{step.name}</h4>
                                                <p className="text-sm text-muted-foreground">
                                                    {step.type === 'import' && `${step.config.rows} rows from ${step.config.source}`}
                                                    {step.type === 'enrich' && `${step.config.sources?.join(', ')} sources`}
                                                    {step.type === 'ai' && `${step.config.model} model`}
                                                </p>
                                            </div>
                                        </div>

                                        <div className="flex items-center gap-2">
                                            {step.credits && (
                                                <Badge variant="secondary" className="text-xs">
                                                    {step.credits} credits
                                                </Badge>
                                            )}
                                            {getStatusIcon(step.status)}
                                            <Button
                                                variant="ghost"
                                                size="sm"
                                                className="h-6 w-6 p-0"
                                                onClick={(e) => {
                                                    e.stopPropagation();
                                                    removeStep(step.id);
                                                }}
                                            >
                                                <Trash2 className="w-3 h-3" />
                                            </Button>
                                        </div>
                                    </div>
                                </div>

                                {/* Connector Arrow */}
                                {index < workflow.length - 1 && (
                                    <div className="flex justify-center py-2">
                                        <ArrowDown className="w-4 h-4 text-muted-foreground" />
                                    </div>
                                )}
                            </div>
                        ))}

                        {/* Add Step Button */}
                        <div className="border-2 border-dashed border-muted-foreground/30 rounded-lg p-4">
                            <div className="flex flex-wrap gap-2 justify-center">
                                {stepTypes.map((stepType) => (
                                    <Button
                                        key={stepType.type}
                                        variant="outline"
                                        size="sm"
                                        onClick={() => addStep(stepType.type)}
                                        className="gap-2"
                                    >
                                        <stepType.icon className="w-3 h-3" />
                                        {stepType.name}
                                    </Button>
                                ))}
                            </div>
                        </div>
                    </div>
                </CardContent>
            </Card>

            {/* Step Configuration Dialog */}
            {selectedStep && (
                <Dialog open={!!selectedStep} onOpenChange={() => setSelectedStep(null)}>
                    <DialogContent className="max-w-2xl">
                        <DialogHeader>
                            <DialogTitle className="flex items-center gap-2">
                                <selectedStep.icon className="w-5 h-5" />
                                Configure {selectedStep.name}
                            </DialogTitle>
                            <DialogDescription>
                                Set up the parameters for this workflow step
                            </DialogDescription>
                        </DialogHeader>

                        <div className="space-y-4">
                            {selectedStep.type === 'import' && (
                                <div className="space-y-4">
                                    <div>
                                        <Label>Data Source</Label>
                                        <Select defaultValue="csv">
                                            <SelectTrigger>
                                                <SelectValue />
                                            </SelectTrigger>
                                            <SelectContent>
                                                <SelectItem value="csv">CSV Upload</SelectItem>
                                                <SelectItem value="xlsx">Excel Upload</SelectItem>
                                                <SelectItem value="paste">Copy & Paste</SelectItem>
                                                <SelectItem value="webhook">Webhook</SelectItem>
                                            </SelectContent>
                                        </Select>
                                    </div>
                                    <div>
                                        <Label>File Upload</Label>
                                        <div className="border-2 border-dashed border-border rounded-lg p-6 text-center">
                                            <Upload className="w-8 h-8 mx-auto text-muted-foreground mb-2" />
                                            <p className="text-sm text-muted-foreground">
                                                Drop your CSV or Excel file here, or click to browse
                                            </p>
                                        </div>
                                    </div>
                                </div>
                            )}

                            {selectedStep.type === 'enrich' && (
                                <div className="space-y-4">
                                    <div>
                                        <Label>Enrichment Sources (Waterfall Order)</Label>
                                        <div className="space-y-2 mt-2">
                                            {['Hunter.io', 'Apollo', 'Debounce', 'Clearbit'].map((source, index) => (
                                                <div key={source} className="flex items-center gap-2 p-2 border rounded">
                                                    <div className="w-6 h-6 bg-muted rounded text-xs flex items-center justify-center">
                                                        {index + 1}
                                                    </div>
                                                    <span className="flex-1">{source}</span>
                                                    <Badge variant="outline" className="text-xs">
                                                        $0.05/credit
                                                    </Badge>
                                                </div>
                                            ))}
                                        </div>
                                    </div>
                                    <div className="flex items-center gap-2">
                                        <input type="checkbox" defaultChecked />
                                        <Label>Stop at first successful result</Label>
                                    </div>
                                </div>
                            )}

                            {selectedStep.type === 'ai' && (
                                <div className="space-y-4">
                                    <div>
                                        <Label>AI Model</Label>
                                        <Select defaultValue="gpt-4">
                                            <SelectTrigger>
                                                <SelectValue />
                                            </SelectTrigger>
                                            <SelectContent>
                                                <SelectItem value="gpt-4">GPT-4</SelectItem>
                                                <SelectItem value="gpt-3.5">GPT-3.5 Turbo</SelectItem>
                                                <SelectItem value="claude">Claude 3</SelectItem>
                                            </SelectContent>
                                        </Select>
                                    </div>
                                    <div>
                                        <Label>Prompt Template</Label>
                                        <Textarea
                                            placeholder="Write a personalized opening line based on the prospect's recent LinkedIn post: {linkedin_post_text}"
                                            defaultValue="Write a personalized opening line based on {linkedin_post_text}"
                                            rows={4}
                                        />
                                        <p className="text-xs text-muted-foreground mt-1">
                                            Use {`{column_name}`} to reference other columns in your data
                                        </p>
                                    </div>
                                    <div>
                                        <Label>Temperature (Creativity)</Label>
                                        <Input type="number" min="0" max="1" step="0.1" defaultValue="0.7" />
                                    </div>
                                </div>
                            )}

                            <div className="flex justify-end gap-2">
                                <Button variant="outline" onClick={() => setSelectedStep(null)}>
                                    Cancel
                                </Button>
                                <Button>Save Configuration</Button>
                            </div>
                        </div>
                    </DialogContent>
                </Dialog>
            )}
        </div>
    );
}