import React, { useState } from 'react';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@repo/design-system/components/ui/card';
import { Button } from '@repo/design-system/components/ui/button';
import { Badge } from '@repo/design-system/components/ui/badge';
import { Input } from '@repo/design-system/components/ui/input';
import { Label } from '@repo/design-system/components/ui/label';
import { Textarea } from '@repo/design-system/components/ui/textarea';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@repo/design-system/components/ui/select';
import { Progress } from '@repo/design-system/components/ui/progress';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@repo/design-system/components/ui/tabs';
import { CopyButton } from '@repo/design-system/components/ui/CopyButton';
import {
    Globe,
    Search,
    Download,
    FileText,
    Users,
    Building,
    Mail,
    Linkedin,
    Twitter,
    Play,
    Pause,
    CheckCircle,
    AlertTriangle,
    Clock,
    Target,
    Newspaper,
    TrendingUp,
    User,
    ExternalLink,
    Filter,
    RefreshCw
} from 'lucide-react';

interface ScrapedData {
    id: string;
    name: string;
    title: string;
    company: string;
    email?: string;
    linkedin?: string;
    twitter?: string;
    bio?: string;
    type: 'investor' | 'journalist' | 'executive';
    source: string;
    confidence: number;
}

interface ScrapeJob {
    id: string;
    url: string;
    type: 'venture_firm' | 'news_site' | 'company_about';
    status: 'queued' | 'running' | 'completed' | 'failed';
    progress: number;
    results: number;
    startTime: Date;
    endTime?: Date;
}

export function WebScraper() {
    const [activeJob, setActiveJob] = useState<ScrapeJob | null>(null);
    const [targetUrl, setTargetUrl] = useState('');
    const [scrapeType, setScrapeType] = useState('venture_firm');
    const [keywords, setKeywords] = useState('');

    const [scrapedData] = useState<ScrapedData[]>([
        {
            id: '1',
            name: 'Sarah Chen',
            title: 'Principal',
            company: 'Sequoia Capital',
            email: 'sarah.chen@sequoiacap.com',
            linkedin: 'linkedin.com/in/sarahchen',
            bio: 'Focus on early-stage SaaS and fintech companies. Former founder of two startups.',
            type: 'investor',
            source: 'sequoiacap.com/team',
            confidence: 95
        },
        {
            id: '2',
            name: 'Marcus Thompson',
            title: 'Senior Tech Reporter',
            company: 'TechCrunch',
            email: 'marcus@techcrunch.com',
            twitter: '@marcustech',
            bio: 'Covering AI, SaaS, and startup funding. 10+ years in tech journalism.',
            type: 'journalist',
            source: 'techcrunch.com/author/marcus-thompson',
            confidence: 88
        },
        {
            id: '3',
            name: 'Emily Rodriguez',
            title: 'Partner',
            company: 'Andreessen Horowitz',
            linkedin: 'linkedin.com/in/emilyrodriguez',
            bio: 'Investing in B2B software and marketplace companies. Former McKinsey consultant.',
            type: 'investor',
            source: 'a16z.com/team',
            confidence: 92
        },
        {
            id: '4',
            name: 'Alex Kumar',
            title: 'Staff Writer',
            company: 'The Information',
            email: 'alex.kumar@theinformation.com',
            twitter: '@alexkumar',
            bio: 'Focuses on enterprise software and startup funding rounds.',
            type: 'journalist',
            source: 'theinformation.com/contributors',
            confidence: 85
        }
    ]);

    const [jobs] = useState<ScrapeJob[]>([
        {
            id: '1',
            url: 'https://sequoiacap.com/team',
            type: 'venture_firm',
            status: 'completed',
            progress: 100,
            results: 12,
            startTime: new Date(Date.now() - 3600000),
            endTime: new Date(Date.now() - 3300000)
        },
        {
            id: '2',
            url: 'https://techcrunch.com/contributors',
            type: 'news_site',
            status: 'completed',
            progress: 100,
            results: 8,
            startTime: new Date(Date.now() - 7200000),
            endTime: new Date(Date.now() - 6900000)
        },
        {
            id: '3',
            url: 'https://a16z.com/team',
            type: 'venture_firm',
            status: 'running',
            progress: 65,
            results: 7,
            startTime: new Date(Date.now() - 1800000)
        }
    ]);

    const startScrape = () => {
        if (!targetUrl) return;

        const newJob: ScrapeJob = {
            id: Date.now().toString(),
            url: targetUrl,
            type: scrapeType as any,
            status: 'running',
            progress: 0,
            results: 0,
            startTime: new Date()
        };

        setActiveJob(newJob);

        // Simulate progress
        const interval = setInterval(() => {
            setActiveJob(prev => {
                if (!prev || prev.progress >= 100) {
                    clearInterval(interval);
                    return prev;
                }
                return {
                    ...prev,
                    progress: Math.min(prev.progress + Math.random() * 15, 100),
                    results: Math.floor((prev.progress / 100) * 10)
                };
            });
        }, 1000);
    };

    const getTypeIcon = (type: string) => {
        switch (type) {
            case 'investor':
                return <TrendingUp className="w-4 h-4 text-success" />;
            case 'journalist':
                return <Newspaper className="w-4 h-4 text-primary" />;
            default:
                return <User className="w-4 h-4 text-muted-foreground" />;
        }
    };

    const getStatusIcon = (status: string) => {
        switch (status) {
            case 'completed':
                return <CheckCircle className="w-4 h-4 text-success" />;
            case 'running':
                return <RefreshCw className="w-4 h-4 text-warning animate-spin" />;
            case 'failed':
                return <AlertTriangle className="w-4 h-4 text-destructive" />;
            default:
                return <Clock className="w-4 h-4 text-muted-foreground" />;
        }
    };

    return (
        <div className="space-y-6">
            {/* Stats Overview */}
            <div className="grid grid-cols-1 md:grid-cols-4 gap-4">
                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <Globe className="w-4 h-4 text-primary" />
                            <span className="text-sm font-medium">URLs Scraped</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{jobs.filter(j => j.status === 'completed').length}</p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <Users className="w-4 h-4 text-success" />
                            <span className="text-sm font-medium">Contacts Found</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{scrapedData.length}</p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <TrendingUp className="w-4 h-4 text-warning" />
                            <span className="text-sm font-medium">Investors</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{scrapedData.filter(d => d.type === 'investor').length}</p>
                    </CardContent>
                </Card>

                <Card>
                    <CardContent className="p-4">
                        <div className="flex items-center gap-2">
                            <Newspaper className="w-4 h-4 text-primary" />
                            <span className="text-sm font-medium">Journalists</span>
                        </div>
                        <p className="text-2xl font-bold mt-1">{scrapedData.filter(d => d.type === 'journalist').length}</p>
                    </CardContent>
                </Card>
            </div>

            <Tabs defaultValue="scraper" className="space-y-6">
                <TabsList className="grid w-full grid-cols-3">
                    <TabsTrigger value="scraper">Web Scraper</TabsTrigger>
                    <TabsTrigger value="results">Results</TabsTrigger>
                    <TabsTrigger value="jobs">Scrape Jobs</TabsTrigger>
                </TabsList>

                <TabsContent value="scraper" className="space-y-6">
                    <Card>
                        <CardHeader>
                            <CardTitle className="flex items-center justify-between">
                                <div className="flex items-center gap-2">
                                    <Globe className="w-5 h-5" />
                                    Web Scraper Configuration
                                </div>
                                <CopyButton text="// Web scraper for finding investors and journalists\n// Extract structured data from public websites" />
                            </CardTitle>
                            <CardDescription>
                                Extract investor and journalist contact information from public websites
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="space-y-6">
                            <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
                                <div className="space-y-4">
                                    <div>
                                        <Label>Target URL</Label>
                                        <Input
                                            placeholder="https://sequoiacap.com/team"
                                            value={targetUrl}
                                            onChange={(e) => setTargetUrl(e.target.value)}
                                        />
                                    </div>

                                    <div>
                                        <Label>Scrape Type</Label>
                                        <Select value={scrapeType} onValueChange={setScrapeType}>
                                            <SelectTrigger>
                                                <SelectValue />
                                            </SelectTrigger>
                                            <SelectContent>
                                                <SelectItem value="venture_firm">Venture Firm Team Page</SelectItem>
                                                <SelectItem value="news_site">News Site Contributors</SelectItem>
                                                <SelectItem value="company_about">Company About/Team Page</SelectItem>
                                            </SelectContent>
                                        </Select>
                                    </div>

                                    <div>
                                        <Label>Keywords (Optional)</Label>
                                        <Textarea
                                            placeholder="AI, SaaS, fintech, early-stage"
                                            value={keywords}
                                            onChange={(e) => setKeywords(e.target.value)}
                                            rows={3}
                                        />
                                        <p className="text-xs text-muted-foreground mt-1">
                                            Filter results by keywords in bio/description
                                        </p>
                                    </div>
                                </div>

                                <div className="space-y-4">
                                    <div className="bg-muted/50 rounded-lg p-4">
                                        <h4 className="font-medium mb-3">Extraction Targets</h4>
                                        <div className="space-y-2 text-sm">
                                            <div className="flex items-center gap-2">
                                                <CheckCircle className="w-3 h-3 text-success" />
                                                <span>Names and job titles</span>
                                            </div>
                                            <div className="flex items-center gap-2">
                                                <CheckCircle className="w-3 h-3 text-success" />
                                                <span>Company affiliations</span>
                                            </div>
                                            <div className="flex items-center gap-2">
                                                <CheckCircle className="w-3 h-3 text-success" />
                                                <span>LinkedIn profiles</span>
                                            </div>
                                            <div className="flex items-center gap-2">
                                                <CheckCircle className="w-3 h-3 text-success" />
                                                <span>Email addresses</span>
                                            </div>
                                            <div className="flex items-center gap-2">
                                                <CheckCircle className="w-3 h-3 text-success" />
                                                <span>Bio/description text</span>
                                            </div>
                                            <div className="flex items-center gap-2">
                                                <CheckCircle className="w-3 h-3 text-success" />
                                                <span>Social media links</span>
                                            </div>
                                        </div>
                                    </div>

                                    <div className="bg-warning/10 border border-warning/25 rounded-lg p-4">
                                        <div className="flex items-center gap-2 mb-2">
                                            <AlertTriangle className="w-4 h-4 text-warning" />
                                            <span className="font-medium text-warning">Compliance Note</span>
                                        </div>
                                        <p className="text-xs text-warning">
                                            Only scrapes publicly available information. Respects robots.txt and rate limits.
                                        </p>
                                    </div>
                                </div>
                            </div>

                            <div className="flex items-center gap-4">
                                <Button
                                    onClick={startScrape}
                                    disabled={!targetUrl || activeJob?.status === 'running'}
                                    className="gap-2"
                                >
                                    <Play className="w-4 h-4" />
                                    Start Scraping
                                </Button>

                                {activeJob?.status === 'running' && (
                                    <Button variant="outline" className="gap-2">
                                        <Pause className="w-4 h-4" />
                                        Pause
                                    </Button>
                                )}
                            </div>

                            {/* Active Job Progress */}
                            {activeJob && (
                                <div className="border rounded-lg p-4 bg-muted/30">
                                    <div className="flex items-center justify-between mb-3">
                                        <div className="flex items-center gap-2">
                                            <RefreshCw className="w-4 h-4 text-primary animate-spin" />
                                            <span className="font-medium">Scraping in progress...</span>
                                        </div>
                                        <Badge variant="outline">{activeJob.progress.toFixed(0)}%</Badge>
                                    </div>

                                    <div className="space-y-2">
                                        <Progress value={activeJob.progress} className="h-2" />
                                        <div className="flex justify-between text-xs text-muted-foreground">
                                            <span>URL: {activeJob.url}</span>
                                            <span>{activeJob.results} contacts found</span>
                                        </div>
                                    </div>
                                </div>
                            )}
                        </CardContent>
                    </Card>
                </TabsContent>

                <TabsContent value="results" className="space-y-6">
                    <Card>
                        <CardHeader>
                            <CardTitle className="flex items-center justify-between">
                                <div className="flex items-center gap-2">
                                    <Users className="w-5 h-5" />
                                    Scraped Contacts
                                </div>
                                <div className="flex items-center gap-2">
                                    <Button variant="outline" size="sm" className="gap-2">
                                        <Filter className="w-4 h-4" />
                                        Filter
                                    </Button>
                                    <Button variant="outline" size="sm" className="gap-2">
                                        <Download className="w-4 h-4" />
                                        Export CSV
                                    </Button>
                                </div>
                            </CardTitle>
                            <CardDescription>
                                Extracted contact information from web scraping operations
                            </CardDescription>
                        </CardHeader>
                        <CardContent>
                            <div className="space-y-4">
                                {scrapedData.map((contact) => (
                                    <div key={contact.id} className="border rounded-lg p-4">
                                        <div className="flex items-start justify-between">
                                            <div className="flex items-start gap-3">
                                                <div className="w-10 h-10 rounded-lg bg-muted flex items-center justify-center">
                                                    {getTypeIcon(contact.type)}
                                                </div>
                                                <div className="flex-1">
                                                    <div className="flex items-center gap-2 mb-1">
                                                        <h4 className="font-medium">{contact.name}</h4>
                                                        <Badge variant="outline" className="text-xs">
                                                            {contact.type}
                                                        </Badge>
                                                        <Badge variant="secondary" className="text-xs">
                                                            {contact.confidence}% confidence
                                                        </Badge>
                                                    </div>
                                                    <p className="text-sm text-muted-foreground">
                                                        {contact.title} at {contact.company}
                                                    </p>
                                                    {contact.bio && (
                                                        <p className="text-xs text-muted-foreground mt-1 line-clamp-2">
                                                            {contact.bio}
                                                        </p>
                                                    )}
                                                </div>
                                            </div>

                                            <div className="flex items-center gap-2">
                                                {contact.email && (
                                                    <Button variant="outline" size="sm" className="gap-1">
                                                        <Mail className="w-3 h-3" />
                                                        Email
                                                    </Button>
                                                )}
                                                {contact.linkedin && (
                                                    <Button variant="outline" size="sm" className="gap-1">
                                                        <Linkedin className="w-3 h-3" />
                                                        LinkedIn
                                                    </Button>
                                                )}
                                                {contact.twitter && (
                                                    <Button variant="outline" size="sm" className="gap-1">
                                                        <Twitter className="w-3 h-3" />
                                                        Twitter
                                                    </Button>
                                                )}
                                            </div>
                                        </div>

                                        <div className="mt-3 pt-3 border-t border-muted flex items-center justify-between text-xs text-muted-foreground">
                                            <span>Source: {contact.source}</span>
                                            <Button variant="ghost" size="sm" className="gap-1 h-6">
                                                <ExternalLink className="w-3 h-3" />
                                                View Source
                                            </Button>
                                        </div>
                                    </div>
                                ))}
                            </div>
                        </CardContent>
                    </Card>
                </TabsContent>

                <TabsContent value="jobs" className="space-y-6">
                    <Card>
                        <CardHeader>
                            <CardTitle className="flex items-center gap-2">
                                <Clock className="w-5 h-5" />
                                Scraping Jobs History
                            </CardTitle>
                            <CardDescription>
                                Track all web scraping operations and their results
                            </CardDescription>
                        </CardHeader>
                        <CardContent>
                            <div className="space-y-4">
                                {jobs.map((job) => (
                                    <div key={job.id} className="border rounded-lg p-4">
                                        <div className="flex items-center justify-between">
                                            <div className="flex items-center gap-3">
                                                {getStatusIcon(job.status)}
                                                <div>
                                                    <h4 className="font-medium">{job.url}</h4>
                                                    <div className="flex items-center gap-2 mt-1">
                                                        <Badge variant="outline" className="text-xs">
                                                            {job.type.replace('_', ' ')}
                                                        </Badge>
                                                        <span className="text-xs text-muted-foreground">
                                                            Started {job.startTime.toLocaleString()}
                                                        </span>
                                                    </div>
                                                </div>
                                            </div>

                                            <div className="text-right">
                                                <p className="font-medium">{job.results} contacts</p>
                                                <p className="text-xs text-muted-foreground capitalize">
                                                    {job.status}
                                                </p>
                                            </div>
                                        </div>

                                        {job.status === 'running' && (
                                            <div className="mt-3">
                                                <Progress value={job.progress} className="h-2" />
                                                <p className="text-xs text-muted-foreground mt-1">
                                                    {job.progress.toFixed(0)}% complete
                                                </p>
                                            </div>
                                        )}
                                    </div>
                                ))}
                            </div>
                        </CardContent>
                    </Card>
                </TabsContent>
            </Tabs>
        </div>
    );
}