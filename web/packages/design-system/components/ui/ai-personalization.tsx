import React, { useState } from 'react';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@repo/design-system/components/ui/card';
import { Button } from '@repo/design-system/components/ui/button';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { Textarea } from '@repo/design-system/components/ui/textarea';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@repo/design-system/components/ui/select';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@repo/design-system/components/ui/tabs';
import { Separator } from '@repo/design-system/components/ui/separator';
import { CopyButton } from '@repo/design-system/components/ui/CopyButton';
import {
    Bot,
    Sparkles,
    MessageSquare,
    Mail,
    Linkedin,
    Twitter,
    RefreshCw,
    ThumbsUp,
    ThumbsDown,
    Copy,
    Edit,
    Zap,
    TrendingUp,
    Target,
    Users,
    Building,
    Globe,
    Calendar,
    DollarSign,
    Award,
    Lightbulb
} from 'lucide-react';

interface PersonalizationTemplate {
    id: string;
    name: string;
    category: 'email' | 'linkedin' | 'twitter' | 'sms';
    prompt: string;
    variables: string[];
    example: string;
    tone: 'professional' | 'casual' | 'friendly' | 'urgent';
}

interface GeneratedContent {
    id: string;
    template: string;
    content: string;
    prospect: {
        name: string;
        company: string;
        title: string;
        recentPost?: string;
        fundingNews?: string;
        techStack?: string[];
    };
    rating?: 'good' | 'bad';
    credits: number;
}

const templates: PersonalizationTemplate[] = [
    {
        id: 'linkedin-post',
        name: 'LinkedIn Post Compliment',
        category: 'email',
        prompt: 'Write a personalized opening line that compliments their recent LinkedIn post: {linkedin_post_text}. Keep it under 25 words and professional.',
        variables: ['linkedin_post_text', 'name', 'company'],
        example: 'Loved your insights on AI automation in sales, Sarah! Your point about human connection really resonated.',
        tone: 'professional'
    },
    {
        id: 'funding-news',
        name: 'Funding Announcement',
        category: 'email',
        prompt: 'Reference their company\'s recent funding news: {funding_news}. Congratulate them and tie it to how our solution could help them scale.',
        variables: ['funding_news', 'name', 'company', 'funding_amount'],
        example: 'Congrats on the Series B! With Stripe scaling rapidly, managing lead enrichment at scale must be top of mind.',
        tone: 'professional'
    },
    {
        id: 'tech-stack',
        name: 'Tech Stack Relevance',
        category: 'email',
        prompt: 'Mention an integration only if {tech_stack} explicitly names it.',
        variables: ['tech_stack', 'name', 'company'],
        example: 'Noticed you\'re using HubSpot and Salesforce. Our platform integrates natively with both to supercharge your workflow.',
        tone: 'professional'
    },
    {
        id: 'mutual-connection',
        name: 'Mutual Connection',
        category: 'linkedin',
        prompt: 'Reference a mutual connection: {mutual_connection} and how they recommended reaching out about {topic}.',
        variables: ['mutual_connection', 'name', 'topic'],
        example: 'Mike Chen mentioned you\'re exploring new lead gen tools. Would love to show you what we\'ve built.',
        tone: 'friendly'
    }
];

export function AIPersonalization() {
    const [selectedTemplate, setSelectedTemplate] = useState<PersonalizationTemplate>(templates[0]);
    const [customPrompt, setCustomPrompt] = useState('');
    const [generatedContent, setGeneratedContent] = useState<GeneratedContent[]>([
        {
            id: '1',
            template: 'LinkedIn Post Compliment',
            content: 'Loved your insights on AI automation in sales, Sarah! Your point about human connection being irreplaceable really resonated with me.',
            prospect: {
                name: 'Sarah Chen',
                company: 'Stripe',
                title: 'VP of Sales',
                recentPost: 'AI will transform sales, but human connection remains irreplaceable. The best reps will use AI to be more human, not less.'
            },
            rating: 'good',
            credits: 2
        },
        {
            id: '2',
            template: 'Funding Announcement',
            content: 'Huge congrats on the $50M Series B! With Notion scaling this rapidly, keeping your sales data clean and enriched must be a growing challenge.',
            prospect: {
                name: 'Marcus Rodriguez',
                company: 'Notion',
                title: 'Head of Growth',
                fundingNews: 'Notion raises $50M Series B to expand AI features'
            },
            rating: 'good',
            credits: 3
        },
        {
            id: '3',
            template: 'Tech Stack Relevance',
            content: 'Saw that Figma uses HubSpot and Intercom. Our enrichment platform has native integrations with both - would love to show you how it could supercharge your lead qualification process.',
            prospect: {
                name: 'Emily Watson',
                company: 'Figma',
                title: 'Director of Marketing',
                techStack: ['HubSpot', 'Intercom', 'Segment', 'Mixpanel']
            },
            credits: 2
        }
    ]);

    const [isGenerating, setIsGenerating] = useState(false);

    const generateContent = async () => {
        setIsGenerating(true);
        // Simulate API call
        setTimeout(() => {
            const newContent: GeneratedContent = {
                id: Date.now().toString(),
                template: selectedTemplate.name,
                content: selectedTemplate.example,
                prospect: {
                    name: 'Alex Johnson',
                    company: 'Shopify',
                    title: 'VP of Sales Operations',
                    recentPost: 'E-commerce is evolving rapidly. The companies that win will be those that can adapt their sales process to match customer behavior.'
                },
                credits: Math.floor(Math.random() * 3) + 1
            };
            setGeneratedContent([newContent, ...generatedContent]);
            setIsGenerating(false);
        }, 2000);
    };

    const rateContent = (id: string, rating: 'good' | 'bad') => {
        setGeneratedContent(generatedContent.map(content =>
            content.id === id ? { ...content, rating } : content
        ));
    };

    const totalCredits = generatedContent.reduce((sum, content) => sum + content.credits, 0);
    const goodRatings = generatedContent.filter(c => c.rating === 'good').length;
    const qualityScore = generatedContent.length > 0 ? Math.round((goodRatings / generatedContent.length) * 100) : 0;

    return (
        <div className="space-y-6">
            {/* Stats Overview */}
            <div className="grid grid-cols-1 md:grid-cols-4 gap-4">
                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <MessageSquare className="w-4 h-4 text-primary" />
                            <span className="text-sm font-medium">Generated</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{generatedContent.length}</p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <Award className="w-4 h-4 text-success" />
                            <span className="text-sm font-medium">Quality Score</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{qualityScore}%</p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <Zap className="w-4 h-4 text-warning" />
                            <span className="text-sm font-medium">Credits Used</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{totalCredits}</p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <TrendingUp className="w-4 h-4 text-teal-500" />
                            <span className="text-sm font-medium">Avg. Length</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">23</p>
                        <p className="text-xs text-muted-foreground">words</p>
                    </CardContent>
                </Card>
            </div>

            <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
                {/* Template Configuration */}
                <Card>
                    <CardHeader>
                        <CardTitle className="flex items-center justify-between">
                            <div className="flex items-center gap-2">
                                <Bot className="w-5 h-5" />
                                AI Personalization Engine
                            </div>
                            <CopyButton text="// AI personalization templates\n// GPT-4 powered content generation" />
                        </CardTitle>
                        <CardDescription>
                            Generate personalized messages using AI and prospect data
                        </CardDescription>
                    </CardHeader>
                    <CardContent>
                        <Tabs defaultValue="templates" className="space-y-4">
                            <TabsList className="grid w-full grid-cols-2">
                                <TabsTrigger value="templates">Templates</TabsTrigger>
                                <TabsTrigger value="custom">Custom Prompt</TabsTrigger>
                            </TabsList>

                            <TabsContent value="templates" className="space-y-4">
                                <div>
                                    <Label>Personalization Template</Label>
                                    <Select
                                        value={selectedTemplate.id}
                                        onValueChange={(value) => setSelectedTemplate(templates.find(t => t.id === value)!)}
                                    >
                                        <SelectTrigger>
                                            <SelectValue />
                                        </SelectTrigger>
                                        <SelectContent>
                                            {templates.map((template) => (
                                                <SelectItem key={template.id} value={template.id}>
                                                    <div className="flex items-center gap-2">
                                                        {template.category === 'email' && <Mail className="w-3 h-3" />}
                                                        {template.category === 'linkedin' && <Linkedin className="w-3 h-3" />}
                                                        {template.category === 'twitter' && <Twitter className="w-3 h-3" />}
                                                        {template.name}
                                                    </div>
                                                </SelectItem>
                                            ))}
                                        </SelectContent>
                                    </Select>
                                </div>

                                <div className="bg-muted/50 rounded-lg p-4">
                                    <h4 className="font-medium mb-2">Template Details</h4>
                                    <p className="text-sm text-muted-foreground mb-3">
                                        {selectedTemplate.prompt}
                                    </p>
                                    <div className="space-y-2">
                                        <div>
                                            <span className="text-xs font-medium">Variables:</span>
                                            <div className="flex flex-wrap gap-1 mt-1">
                                                {selectedTemplate.variables.map((variable) => (
                                                    <Badge key={variable} variant="outline" className="text-xs">
                                                        {`{${variable}}`}
                                                    </Badge>
                                                ))}
                                            </div>
                                        </div>
                                        <div>
                                            <span className="text-xs font-medium">Example:</span>
                                            <p className="text-xs text-muted-foreground mt-1 italic">
                                                "{selectedTemplate.example}"
                                            </p>
                                        </div>
                                    </div>
                                </div>
                            </TabsContent>

                            <TabsContent value="custom" className="space-y-4">
                                <div>
                                    <Label>Custom Prompt</Label>
                                    <Textarea
                                        placeholder="Write a personalized opening line based on {linkedin_post_text}. Reference their company {company} and keep it under 25 words."
                                        value={customPrompt}
                                        onChange={(e) => setCustomPrompt(e.target.value)}
                                        rows={4}
                                    />
                                    <p className="text-xs text-muted-foreground mt-1">
                                        Use {`{variable_name}`} to reference columns from your data
                                    </p>
                                </div>

                                <div>
                                    <Label>AI Model</Label>
                                    <Select defaultValue="gpt-4">
                                        <SelectTrigger>
                                            <SelectValue />
                                        </SelectTrigger>
                                        <SelectContent>
                                            <SelectItem value="gpt-4">GPT-4 (2 credits)</SelectItem>
                                            <SelectItem value="gpt-3.5">GPT-3.5 Turbo (1 credit)</SelectItem>
                                            <SelectItem value="claude">Claude 3 (3 credits)</SelectItem>
                                        </SelectContent>
                                    </Select>
                                </div>

                                <div className="grid grid-cols-2 gap-4">
                                    <div>
                                        <Label>Temperature</Label>
                                        <Input type="number" min="0" max="1" step="0.1" defaultValue="0.7" />
                                    </div>
                                    <div>
                                        <Label>Max Length</Label>
                                        <Input type="number" min="10" max="100" defaultValue="25" />
                                    </div>
                                </div>
                            </TabsContent>
                        </Tabs>

                        <Button
                            onClick={generateContent}
                            disabled={isGenerating}
                            className="w-full gap-2"
                        >
                            {isGenerating ? (
                                <RefreshCw className="w-4 h-4 animate-spin" />
                            ) : (
                                <Sparkles className="w-4 h-4" />
                            )}
                            {isGenerating ? 'Generating...' : 'Generate Personalized Content'}
                        </Button>
                    </CardContent>
                </Card>

                {/* Generated Content */}
                <Card>
                    <CardHeader>
                        <CardTitle className="flex items-center gap-2">
                            <MessageSquare className="w-5 h-5" />
                            Generated Content
                        </CardTitle>
                        <CardDescription>
                            AI-generated personalized messages for your prospects
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        {generatedContent.map((content) => (
                            <div key={content.id} className="border rounded-lg p-4 space-y-3">
                                {/* Prospect Info */}
                                <div className="flex items-center justify-between">
                                    <div>
                                        <p className="font-medium">{content.prospect.name}</p>
                                        <p className="text-sm text-muted-foreground">
                                            {content.prospect.title} at {content.prospect.company}
                                        </p>
                                    </div>
                                    <div className="flex items-center gap-2">
                                        <Badge variant="outline" className="text-xs">
                                            {content.template}
                                        </Badge>
                                        <Badge variant="secondary" className="text-xs">
                                            {content.credits} credits
                                        </Badge>
                                    </div>
                                </div>

                                {/* Generated Content */}
                                <div className="bg-muted/30 rounded-lg p-3">
                                    <p className="text-sm">{content.content}</p>
                                </div>

                                {/* Context Data */}
                                {(content.prospect.recentPost || content.prospect.fundingNews || content.prospect.techStack) && (
                                    <div className="text-xs text-muted-foreground space-y-1">
                                        {content.prospect.recentPost && (
                                            <div>
                                                <span className="font-medium">LinkedIn Post:</span> "{content.prospect.recentPost}"
                                            </div>
                                        )}
                                        {content.prospect.fundingNews && (
                                            <div>
                                                <span className="font-medium">Recent News:</span> {content.prospect.fundingNews}
                                            </div>
                                        )}
                                        {content.prospect.techStack && (
                                            <div className="flex items-center gap-1">
                                                <span className="font-medium">Tech Stack:</span>
                                                {content.prospect.techStack.map((tech) => (
                                                    <Badge key={tech} variant="outline" className="text-xs">
                                                        {tech}
                                                    </Badge>
                                                ))}
                                            </div>
                                        )}
                                    </div>
                                )}

                                {/* Actions */}
                                <div className="flex items-center justify-between">
                                    <div className="flex items-center gap-2">
                                        <Button
                                            variant={content.rating === 'good' ? 'default' : 'outline'}
                                            size="sm"
                                            onClick={() => rateContent(content.id, 'good')}
                                            className="gap-1"
                                        >
                                            <ThumbsUp className="w-3 h-3" />
                                        </Button>
                                        <Button
                                            variant={content.rating === 'bad' ? 'destructive' : 'outline'}
                                            size="sm"
                                            onClick={() => rateContent(content.id, 'bad')}
                                            className="gap-1"
                                        >
                                            <ThumbsDown className="w-3 h-3" />
                                        </Button>
                                    </div>
                                    <div className="flex items-center gap-2">
                                        <Button variant="outline" size="sm" className="gap-1">
                                            <Edit className="w-3 h-3" />
                                            Edit
                                        </Button>
                                        <Button variant="outline" size="sm" className="gap-1">
                                            <Copy className="w-3 h-3" />
                                            Copy
                                        </Button>
                                    </div>
                                </div>
                            </div>
                        ))}

                        {generatedContent.length === 0 && (
                            <div className="text-center py-8 text-muted-foreground">
                                <Lightbulb className="w-12 h-12 mx-auto mb-4 opacity-50" />
                                <p>No content generated yet.</p>
                                <p className="text-sm">Click "Generate" to create personalized messages.</p>
                            </div>
                        )}
                    </CardContent>
                </Card>
            </div>
        </div>
    );
}