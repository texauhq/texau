import React, { useState } from 'react';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@repo/design-system/components/ui/card';
import { Button } from '@repo/design-system/components/ui/button';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Input } from '@repo/design-system/components/ui/input';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@repo/design-system/components/ui/tabs';
import { CopyButton } from '@repo/design-system/components/ui/CopyButton';
import {
    FileText,
    Search,
    Star,
    Clock,
    Users,
    TrendingUp,
    Mail,
    Linkedin,
    Building,
    Globe,
    Bot,
    Database,
    Filter,
    Play,
    Copy,
    Edit,
    Eye,
    Download,
    Upload,
    Zap,
    Target,
    MessageSquare,
    BarChart3
} from 'lucide-react';

interface Template {
    id: string;
    name: string;
    description: string;
    category: 'sales' | 'marketing' | 'recruiting' | 'fundraising' | 'research';
    difficulty: 'beginner' | 'intermediate' | 'advanced';
    estimatedTime: string;
    steps: number;
    credits: number;
    uses: number;
    rating: number;
    icon: React.ElementType;
    tags: string[];
    author: string;
    featured: boolean;
    workflow: Array<{
        step: string;
        type: string;
        description: string;
    }>;
}

export function TemplateLibrary() {
    const [searchQuery, setSearchQuery] = useState('');
    const [selectedCategory, setSelectedCategory] = useState('all');
    const [sortBy, setSortBy] = useState('popular');

    const templates: Template[] = [
        {
            id: '1',
            name: 'LinkedIn Profile to Email',
            description: 'Extract contact information from LinkedIn profiles with high-accuracy email finding',
            category: 'sales',
            difficulty: 'beginner',
            estimatedTime: '2-3 minutes',
            steps: 4,
            credits: 5,
            uses: 12543,
            rating: 4.8,
            icon: Linkedin,
            tags: ['linkedin', 'email', 'contact-enrichment'],
            author: 'TexAu Team',
            featured: true,
            workflow: [
                { step: 'Import LinkedIn URLs', type: 'import', description: 'Upload CSV or paste URLs' },
                { step: 'Extract Profile Data', type: 'enrichment', description: 'Get name, company, title' },
                { step: 'Find Email Addresses', type: 'enrichment', description: 'Hunter.io → Apollo → Debounce waterfall' },
                { step: 'Export Results', type: 'export', description: 'Download enriched contact list' }
            ]
        },
        {
            id: '2',
            name: 'Company Research & Outreach',
            description: 'Comprehensive company analysis with decision-maker identification and personalized messaging',
            category: 'sales',
            difficulty: 'intermediate',
            estimatedTime: '5-7 minutes',
            steps: 6,
            credits: 15,
            uses: 8932,
            rating: 4.7,
            icon: Building,
            tags: ['company-research', 'decision-makers', 'personalization'],
            author: 'Sarah Chen',
            featured: true,
            workflow: [
                { step: 'Import Company URLs', type: 'import', description: 'Company websites or LinkedIn pages' },
                { step: 'Extract Company Data', type: 'enrichment', description: 'Size, industry, funding, tech stack' },
                { step: 'Find Decision Makers', type: 'enrichment', description: 'C-level and VP contacts' },
                { step: 'Enrich Contact Info', type: 'enrichment', description: 'Email and LinkedIn profiles' },
                { step: 'Generate Personalized Messaging', type: 'ai', description: 'AI-powered outreach templates' },
                { step: 'Export Campaign Data', type: 'export', description: 'CRM-ready contact list' }
            ]
        },
        {
            id: '3',
            name: 'Competitor Analysis Deep Dive',
            description: 'Analyze competitor websites, team members, and recent news for strategic insights',
            category: 'research',
            difficulty: 'advanced',
            estimatedTime: '10-15 minutes',
            steps: 8,
            credits: 25,
            uses: 4521,
            rating: 4.9,
            icon: BarChart3,
            tags: ['competitors', 'market-research', 'team-analysis'],
            author: 'Marcus Rodriguez',
            featured: false,
            workflow: [
                { step: 'Import Competitor URLs', type: 'import', description: 'Competitor website URLs' },
                { step: 'Scrape Company Info', type: 'scraping', description: 'About pages, team pages' },
                { step: 'Extract Leadership Team', type: 'enrichment', description: 'Key executives and their backgrounds' },
                { step: 'Analyze Tech Stack', type: 'enrichment', description: 'Technologies and tools used' },
                { step: 'Find Recent News', type: 'enrichment', description: 'Funding, partnerships, launches' },
                { step: 'Social Media Analysis', type: 'enrichment', description: 'LinkedIn, Twitter activity' },
                { step: 'Generate Insights Report', type: 'ai', description: 'AI-powered competitive analysis' },
                { step: 'Export Strategic Brief', type: 'export', description: 'Comprehensive competitor report' }
            ]
        },
        {
            id: '4',
            name: 'Investor Outreach Pipeline',
            description: 'Build targeted investor lists based on portfolio companies and investment thesis',
            category: 'fundraising',
            difficulty: 'intermediate',
            estimatedTime: '8-12 minutes',
            steps: 7,
            credits: 20,
            uses: 2156,
            rating: 4.6,
            icon: TrendingUp,
            tags: ['investors', 'fundraising', 'portfolio-analysis'],
            author: 'Emily Watson',
            featured: true,
            workflow: [
                { step: 'Import VC Firm URLs', type: 'import', description: 'Venture capital firm websites' },
                { step: 'Scrape Team Pages', type: 'scraping', description: 'Extract investor profiles' },
                { step: 'Analyze Portfolio Companies', type: 'enrichment', description: 'Investment focus and stage' },
                { step: 'Find Contact Information', type: 'enrichment', description: 'Email and LinkedIn profiles' },
                { step: 'Score Investment Fit', type: 'ai', description: 'Match against your startup profile' },
                { step: 'Generate Pitch Personalization', type: 'ai', description: 'Tailored pitch angles' },
                { step: 'Export Investor Database', type: 'export', description: 'Prioritized investor outreach list' }
            ]
        },
        {
            id: '5',
            name: 'Content Creator Outreach',
            description: 'Find and reach out to relevant bloggers, podcasters, and content creators',
            category: 'marketing',
            difficulty: 'beginner',
            estimatedTime: '4-6 minutes',
            steps: 5,
            credits: 12,
            uses: 6789,
            rating: 4.5,
            icon: MessageSquare,
            tags: ['content-creators', 'influencers', 'pr'],
            author: 'Alex Johnson',
            featured: false,
            workflow: [
                { step: 'Define Target Keywords', type: 'setup', description: 'Topics and industry keywords' },
                { step: 'Search Content Platforms', type: 'scraping', description: 'Blogs, YouTube, podcasts' },
                { step: 'Extract Creator Profiles', type: 'enrichment', description: 'Audience size, engagement rates' },
                { step: 'Find Contact Methods', type: 'enrichment', description: 'Email, social media, contact forms' },
                { step: 'Export Outreach List', type: 'export', description: 'Creator contact database' }
            ]
        },
        {
            id: '6',
            name: 'Job Candidate Sourcing',
            description: 'Source potential candidates from competitor companies and professional networks',
            category: 'recruiting',
            difficulty: 'intermediate',
            estimatedTime: '6-8 minutes',
            steps: 6,
            credits: 18,
            uses: 3421,
            rating: 4.4,
            icon: Users,
            tags: ['recruiting', 'candidates', 'talent-sourcing'],
            author: 'David Kim',
            featured: false,
            workflow: [
                { step: 'Define Role Requirements', type: 'setup', description: 'Skills, experience, location' },
                { step: 'Identify Target Companies', type: 'research', description: 'Competitor and similar companies' },
                { step: 'Scrape Employee Lists', type: 'scraping', description: 'LinkedIn company pages' },
                { step: 'Filter by Role Match', type: 'ai', description: 'AI-powered candidate scoring' },
                { step: 'Enrich Contact Data', type: 'enrichment', description: 'Email and profile information' },
                { step: 'Export Candidate Pipeline', type: 'export', description: 'Qualified candidate database' }
            ]
        }
    ];

    const filteredTemplates = templates.filter(template => {
        const matchesSearch = template.name.toLowerCase().includes(searchQuery.toLowerCase()) ||
            template.description.toLowerCase().includes(searchQuery.toLowerCase()) ||
            template.tags.some(tag => tag.toLowerCase().includes(searchQuery.toLowerCase()));

        const matchesCategory = selectedCategory === 'all' || template.category === selectedCategory;

        return matchesSearch && matchesCategory;
    });

    const sortedTemplates = [...filteredTemplates].sort((a, b) => {
        switch (sortBy) {
            case 'popular':
                return b.uses - a.uses;
            case 'rating':
                return b.rating - a.rating;
            case 'newest':
                return a.id.localeCompare(b.id);
            default:
                return 0;
        }
    });

    const getDifficultyColor = (difficulty: string) => {
        switch (difficulty) {
            case 'beginner':
                return 'bg-success/15 text-success';
            case 'intermediate':
                return 'bg-warning/15 text-warning';
            case 'advanced':
                return 'bg-destructive/15 text-destructive';
            default:
                return 'bg-muted';
        }
    };

    const getCategoryIcon = (category: string) => {
        switch (category) {
            case 'sales':
                return Target;
            case 'marketing':
                return TrendingUp;
            case 'recruiting':
                return Users;
            case 'fundraising':
                return TrendingUp;
            case 'research':
                return BarChart3;
            default:
                return FileText;
        }
    };

    return (
        <div className="space-y-6">
            {/* Header */}
            <div className="flex items-center justify-between">
                <div>
                    <h3 className="text-lg font-semibold">Template Library</h3>
                    <p className="text-sm text-muted-foreground">
                        Pre-built workflows for common sales, marketing, and research tasks
                    </p>
                </div>
                <Button className="gap-2">
                    <Upload className="w-4 h-4" />
                    Submit Template
                </Button>
            </div>

            {/* Stats */}
            <div className="grid grid-cols-1 md:grid-cols-4 gap-4">
                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <FileText className="w-4 h-4 text-primary" />
                            <span className="text-sm font-medium">Total Templates</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{templates.length}</p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <Star className="w-4 h-4 text-warning" />
                            <span className="text-sm font-medium">Featured</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{templates.filter(t => t.featured).length}</p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <Play className="w-4 h-4 text-success" />
                            <span className="text-sm font-medium">Total Uses</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{templates.reduce((sum, t) => sum + t.uses, 0).toLocaleString()}</p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <Users className="w-4 h-4 text-teal-500" />
                            <span className="text-sm font-medium">Contributors</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{new Set(templates.map(t => t.author)).size}</p>
                    </CardContent>
                </Card>
            </div>

            {/* Filters */}
            <Card>
                <CardContent className="p-4">
                    <div className="flex flex-col sm:flex-row gap-4 items-start sm:items-center">
                        <div className="flex-1">
                            <div className="relative">
                                <Search className="absolute left-3 top-1/2 transform -translate-y-1/2 w-4 h-4 text-muted-foreground" />
                                <Input
                                    placeholder="Search templates..."
                                    value={searchQuery}
                                    onChange={(e) => setSearchQuery(e.target.value)}
                                    className="pl-10"
                                />
                            </div>
                        </div>

                        <div className="flex gap-2">
                            <Button
                                variant={selectedCategory === 'all' ? 'default' : 'outline'}
                                size="sm"
                                onClick={() => setSelectedCategory('all')}
                            >
                                All
                            </Button>
                            {['sales', 'marketing', 'recruiting', 'fundraising', 'research'].map(category => (
                                <Button
                                    key={category}
                                    variant={selectedCategory === category ? 'default' : 'outline'}
                                    size="sm"
                                    onClick={() => setSelectedCategory(category)}
                                    className="capitalize"
                                >
                                    {category}
                                </Button>
                            ))}
                        </div>

                        <select
                            value={sortBy}
                            onChange={(e) => setSortBy(e.target.value)}
                            className="px-3 py-2 border border-border rounded-md text-sm"
                        >
                            <option value="popular">Most Popular</option>
                            <option value="rating">Highest Rated</option>
                            <option value="newest">Newest</option>
                        </select>
                    </div>
                </CardContent>
            </Card>

            {/* Templates Grid */}
            <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
                {sortedTemplates.map((template) => {
                    const CategoryIcon = getCategoryIcon(template.category);

                    return (
                        <Card key={template.id} className={template.featured ? 'border-primary/50 shadow-md' : ''}>
                            <CardHeader>
                                <div className="flex items-start justify-between">
                                    <div className="flex items-start gap-3">
                                        <div className="w-10 h-10 rounded-lg bg-primary/10 flex items-center justify-center">
                                            <template.icon className="w-5 h-5 text-primary" />
                                        </div>
                                        <div className="flex-1">
                                            <div className="flex items-center gap-2">
                                                <CardTitle className="text-base">{template.name}</CardTitle>
                                                {template.featured && (
                                                    <Badge className="bg-primary text-primary-foreground text-xs">
                                                        <Star className="w-3 h-3 mr-1" />
                                                        Featured
                                                    </Badge>
                                                )}
                                            </div>
                                            <CardDescription className="mt-1">
                                                {template.description}
                                            </CardDescription>
                                        </div>
                                    </div>
                                    <CopyButton text={`// Template: ${template.name}\n// ${template.workflow.map(w => w.step).join(' → ')}`} />
                                </div>
                            </CardHeader>

                            <CardContent className="space-y-4">
                                {/* Metadata */}
                                <div className="flex items-center gap-4 text-sm">
                                    <div className="flex items-center gap-1">
                                        <CategoryIcon className="w-3 h-3" />
                                        <span className="capitalize">{template.category}</span>
                                    </div>
                                    <Badge className={getDifficultyColor(template.difficulty)} variant="secondary">
                                        {template.difficulty}
                                    </Badge>
                                    <div className="flex items-center gap-1">
                                        <Clock className="w-3 h-3" />
                                        <span>{template.estimatedTime}</span>
                                    </div>
                                    <div className="flex items-center gap-1">
                                        <Zap className="w-3 h-3" />
                                        <span>{template.credits} credits</span>
                                    </div>
                                </div>

                                {/* Tags */}
                                <div className="flex flex-wrap gap-1">
                                    {template.tags.map((tag) => (
                                        <Badge key={tag} variant="outline" className="text-xs">
                                            {tag}
                                        </Badge>
                                    ))}
                                </div>

                                {/* Workflow Preview */}
                                <div className="space-y-2">
                                    <h4 className="text-sm font-medium">Workflow Steps:</h4>
                                    <div className="text-xs text-muted-foreground space-y-1">
                                        {template.workflow.slice(0, 3).map((step, index) => (
                                            <div key={index} className="flex items-center gap-2">
                                                <span className="w-4 h-4 rounded-full bg-primary/20 text-primary text-xs flex items-center justify-center">
                                                    {index + 1}
                                                </span>
                                                <span>{step.step}</span>
                                            </div>
                                        ))}
                                        {template.workflow.length > 3 && (
                                            <div className="flex items-center gap-2 text-muted-foreground">
                                                <span className="w-4 h-4 rounded-full bg-muted text-xs flex items-center justify-center">
                                                    +
                                                </span>
                                                <span>{template.workflow.length - 3} more steps...</span>
                                            </div>
                                        )}
                                    </div>
                                </div>

                                {/* Stats */}
                                <div className="flex items-center justify-between pt-2 border-t">
                                    <div className="flex items-center gap-4 text-xs text-muted-foreground">
                                        <div className="flex items-center gap-1">
                                            <Star className="w-3 h-3 fill-current text-warning" />
                                            <span>{template.rating}</span>
                                        </div>
                                        <div className="flex items-center gap-1">
                                            <Eye className="w-3 h-3" />
                                            <span>{template.uses.toLocaleString()} uses</span>
                                        </div>
                                        <span>by {template.author}</span>
                                    </div>

                                    <div className="flex items-center gap-2">
                                        <Button variant="ghost" size="sm" className="h-6 gap-1">
                                            <Star className="w-3 h-3" />
                                        </Button>
                                        <Button variant="ghost" size="sm" className="h-6 gap-1">
                                            <Copy className="w-3 h-3" />
                                        </Button>
                                        <Button size="sm" className="gap-1">
                                            <Play className="w-3 h-3" />
                                            Use Template
                                        </Button>
                                    </div>
                                </div>
                            </CardContent>
                        </Card>
                    );
                })}
            </div>

            {filteredTemplates.length === 0 && (
                <Card>
                    <CardContent className="p-8 text-center">
                        <Search className="w-12 h-12 text-muted-foreground mx-auto mb-4" />
                        <h3 className="font-medium mb-2">No templates found</h3>
                        <p className="text-sm text-muted-foreground">
                            Try adjusting your search or filter criteria
                        </p>
                    </CardContent>
                </Card>
            )}
        </div>
    );
}